//! C ABI for headless Blitz rendering.
//!
//! The Go backend owns Markdown conversion and image encoding. This bridge
//! owns the Blitz context, HTML rendering, RGBA buffers, and native errors.
//!
//! Design constraints that come from being a static library rather than a binary:
//!
//! * Nothing panics across the FFI boundary. Every entry point wraps its body in
//!   `catch_unwind` and converts a panic into `BLITZ_ERR_PANIC`.
//! * No global state is installed on load (no logger, no panic hook, no
//!   `#[tokio::main]`). The tokio runtime lives inside an explicit context handle
//!   whose lifetime the caller controls.
//! * The asset-settling loop is bounded by a timeout instead of spinning
//!   forever. The example's `loop { resolve; if net.is_empty() { break } }` is a
//!   busy-wait that never terminates if a fetch hangs.
//! * All allocations returned to C are freed by matching `blitz_*_free` calls,
//!   never by the host allocator.

// Every entry point here is `unsafe extern "C"` and takes raw pointers, so
// clippy's safety-doc lint fires on all of them. The contracts are stated in
// blitz.h, which is what a caller actually reads; duplicating them as rustdoc
// "# Safety" sections would drift.
#![allow(clippy::missing_safety_doc)]

use std::ffi::{CStr, CString, c_char, c_int};
use std::panic::{AssertUnwindSafe, catch_unwind};
use std::ptr;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

mod net;

// Go 调用线程没有 Cocoa 事件循环；每次渲染显式排空 CoreText 的自动释放对象。
#[cfg(target_os = "macos")]
struct AutoreleasePool(*mut std::ffi::c_void);

#[cfg(target_os = "macos")]
#[link(name = "objc")]
unsafe extern "C" {
    fn objc_autoreleasePoolPush() -> *mut std::ffi::c_void;
    fn objc_autoreleasePoolPop(pool: *mut std::ffi::c_void);
}

#[cfg(target_os = "macos")]
impl AutoreleasePool {
    fn new() -> Self {
        Self(unsafe { objc_autoreleasePoolPush() })
    }
}

#[cfg(target_os = "macos")]
impl Drop for AutoreleasePool {
    fn drop(&mut self) {
        unsafe { objc_autoreleasePoolPop(self.0) };
    }
}

use anyrender::{PaintScene as _, render_to_buffer};
use anyrender_vello_cpu::VelloCpuImageRenderer;
use blitz_dom::{DocumentConfig, MediaType, util::Color};
use blitz_html::HtmlDocument;
use blitz_paint::paint_scene;
use blitz_traits::shell::{ColorScheme, Viewport};
use peniko::Fill;
use peniko::kurbo::Rect;

const DEFAULT_USER_AGENT: &str =
    "Mozilla/5.0 (X11; Linux x86_64; rv:60.0) Gecko/20100101 Firefox/81.0";

// ---------------------------------------------------------------------------
// Status codes
// ---------------------------------------------------------------------------

pub const BLITZ_OK: c_int = 0;
pub const BLITZ_ERR_INVALID_ARG: c_int = -1;
pub const BLITZ_ERR_INVALID_UTF8: c_int = -2;
pub const BLITZ_ERR_NETWORK: c_int = -4;
pub const BLITZ_ERR_RENDER: c_int = -6;
pub const BLITZ_ERR_PANIC: c_int = -7;

// ---------------------------------------------------------------------------
// Size limit
// ---------------------------------------------------------------------------

/// The most pixels that a render can have across.
pub const MAX_RENDER_WIDTH: u32 = 65408;

/// The most pixels that a render can have down.
pub const MAX_RENDER_HEIGHT: u32 = 65532;

/// Fails if `css` CSS pixels at `scale` is more than `limit` device pixels.
/// `axis` is "wide" or "tall", and `hint` says what to lower.
///
/// The CPU renderer takes its width and height as `u16`. `anyrender_vello_cpu`
/// casts them with `as u16` and does not check them. Past 65535 the size wraps
/// around modulo 65536, and the renderer draws a short image. The caller then saw
/// "renderer produced N bytes, expected M", with no word about the limit.
///
/// The real limits are a little lower than 65535, because vello rounds the size
/// up to whole tiles before it counts, and a size that rounds past 65535 panics
/// ("called `Option::unwrap()` on a `None` value", in vello_common). The height
/// renders up to 65532 rows, which is a multiple of the 4 row tile, and fails at
/// 65533. The width was measured: 65408 columns render and 65409 do not, which
/// fits a round up to a multiple of 128. These are the CPU renderer's limits and
/// not a GPU texture limit.
fn check_render_size(
    axis: &str,
    css: f64,
    scale: f64,
    limit: u32,
    hint: &str,
) -> Result<(), (c_int, String)> {
    let pixels = (css * scale).round() as u64;
    if pixels > limit as u64 {
        return Err((
            BLITZ_ERR_INVALID_ARG,
            format!(
                "the render would be {pixels} pixels {axis} ({css} CSS px at scale {scale}), \
                 and the renderer draws at most {limit} pixels {axis}. {hint}"
            ),
        ));
    }
    Ok(())
}

// ---------------------------------------------------------------------------
// Thread-local error channel
// ---------------------------------------------------------------------------

thread_local! {
    static LAST_ERROR: std::cell::RefCell<Option<CString>> =
        const { std::cell::RefCell::new(None) };
}

fn set_error(msg: impl Into<Vec<u8>>) {
    let cleaned: Vec<u8> = msg.into().into_iter().filter(|b| *b != 0).collect();
    let c = CString::new(cleaned).unwrap_or_else(|_| CString::new("unknown error").unwrap());
    LAST_ERROR.with(|slot| *slot.borrow_mut() = Some(c));
}

fn clear_error() {
    LAST_ERROR.with(|slot| *slot.borrow_mut() = None);
}

/// Message for the most recent failure **on the calling thread**.
///
/// Returns NULL when there is no pending error. The pointer is owned by the
/// library and is invalidated by the next `blitz_*` call on this thread, so copy
/// the string if you need to keep it.
#[unsafe(no_mangle)]
pub extern "C" fn blitz_last_error_message() -> *const c_char {
    LAST_ERROR.with(|slot| match slot.borrow().as_ref() {
        Some(c) => c.as_ptr(),
        None => ptr::null(),
    })
}

// ---------------------------------------------------------------------------
// Options
// ---------------------------------------------------------------------------

pub const BLITZ_COLOR_SCHEME_LIGHT: u32 = 0;
pub const BLITZ_COLOR_SCHEME_DARK: u32 = 1;

/// `@media screen` rules apply. The default, and what a screenshot wants.
pub const BLITZ_MEDIA_TYPE_SCREEN: u8 = 0;
/// `@media print` rules apply. Styling only — this does not paginate.
pub const BLITZ_MEDIA_TYPE_PRINT: u8 = 1;

#[repr(C)]
#[derive(Clone, Copy)]
pub struct BlitzRenderOptions {
    /// Viewport width in CSS pixels. 0 -> 1200.
    pub width: u32,
    /// Minimum viewport height in CSS pixels. 0 -> 800.
    pub height: u32,
    /// Device pixel ratio. <= 0.0 -> 1.0.
    pub scale: f32,
    /// Hard cap on the rendered height in CSS pixels, before scale. 0 -> 4000.
    pub max_height: u32,
    /// `BLITZ_COLOR_SCHEME_*`.
    pub color_scheme: u32,
    /// Backdrop painted under the document, as 0xRRGGBBAA. An alpha of 0 leaves
    /// the buffer transparent, which is what you want when compositing.
    pub background_rgba: u32,
    /// How long to keep resolving while sub-resources are still in flight.
    /// 0 -> 10000.
    pub net_timeout_ms: u32,
    /// NUL-terminated override, or NULL for the default Firefox-ish string.
    pub user_agent: *const c_char,
    /// 0 disables all sub-resource fetching (images, stylesheets, fonts).
    pub enable_net: u8,
    /// Grow the render height to fit the document instead of clipping to
    /// `height`. This is the screenshot example's behaviour.
    pub fit_content_height: u8,
    /// `BLITZ_MEDIA_TYPE_*`. Selects which `@media` rules apply. `print` is
    /// what you want when producing a document rather than a screenshot: it
    /// drops nav and ad chrome and switches print stylesheets on. It does NOT
    /// paginate — Blitz has no fragmentation, so `@page` and `page-break-*`
    /// are parsed and ignored.
    pub media_type: u8,
    pub _reserved: [u8; 1],
    /// NULL renders the page; otherwise capture the first matching element.
    pub selector: *const c_char,
}

impl Default for BlitzRenderOptions {
    fn default() -> Self {
        Self {
            width: 1200,
            height: 800,
            scale: 1.0,
            max_height: 4000,
            color_scheme: BLITZ_COLOR_SCHEME_LIGHT,
            background_rgba: 0xFFFF_FFFF,
            net_timeout_ms: 10_000,
            user_agent: ptr::null(),
            enable_net: 1,
            fit_content_height: 1,
            media_type: BLITZ_MEDIA_TYPE_SCREEN,
            _reserved: [0; 1],
            selector: ptr::null(),
        }
    }
}

/// Zero-initialised structs are legal but ambiguous; prefer this so new fields
/// pick up sensible values without changing call sites.
#[unsafe(no_mangle)]
pub extern "C" fn blitz_render_options_default() -> BlitzRenderOptions {
    BlitzRenderOptions::default()
}

struct ResolvedOptions {
    css_width: u32,
    css_height: u32,
    scale: f64,
    max_height: u32,
    color_scheme: ColorScheme,
    background: Option<Color>,
    net_timeout: Duration,
    user_agent: String,
    enable_net: bool,
    fit_content_height: bool,
    media_type: MediaType,
    selector: Option<String>,
}

impl ResolvedOptions {
    /// # Safety
    /// `opts` must be NULL or point to a valid `BlitzRenderOptions`, whose
    /// `user_agent` is NULL or a valid NUL-terminated string.
    unsafe fn from_raw(opts: *const BlitzRenderOptions) -> Result<Self, (c_int, String)> {
        let raw = if opts.is_null() {
            BlitzRenderOptions::default()
        } else {
            unsafe { *opts }
        };

        let user_agent = if raw.user_agent.is_null() {
            DEFAULT_USER_AGENT.to_owned()
        } else {
            unsafe { CStr::from_ptr(raw.user_agent) }
                .to_str()
                .map_err(|_| {
                    (
                        BLITZ_ERR_INVALID_UTF8,
                        "user_agent is not valid UTF-8".to_owned(),
                    )
                })?
                .to_owned()
        };

        let alpha = (raw.background_rgba & 0xFF) as u8;
        let background = (alpha != 0).then(|| {
            Color::from_rgba8(
                ((raw.background_rgba >> 24) & 0xFF) as u8,
                ((raw.background_rgba >> 16) & 0xFF) as u8,
                ((raw.background_rgba >> 8) & 0xFF) as u8,
                alpha,
            )
        });

        let resolved = Self {
            css_width: if raw.width == 0 { 1200 } else { raw.width },
            css_height: if raw.height == 0 { 800 } else { raw.height },
            scale: if raw.scale <= 0.0 {
                1.0
            } else {
                raw.scale as f64
            },
            max_height: if raw.max_height == 0 {
                4000
            } else {
                raw.max_height
            },
            color_scheme: match raw.color_scheme {
                BLITZ_COLOR_SCHEME_DARK => ColorScheme::Dark,
                _ => ColorScheme::Light,
            },
            background,
            net_timeout: Duration::from_millis(if raw.net_timeout_ms == 0 {
                10_000
            } else {
                raw.net_timeout_ms as u64
            }),
            user_agent,
            enable_net: raw.enable_net != 0,
            fit_content_height: raw.fit_content_height != 0,
            media_type: match raw.media_type {
                BLITZ_MEDIA_TYPE_PRINT => MediaType::print(),
                _ => MediaType::screen(),
            },
            selector: if raw.selector.is_null() {
                None
            } else {
                Some(cstr(raw.selector, "selector")?.to_owned())
            },
        };

        // The width is known now, and so is the height when it does not follow
        // the content. Fail before a page is fetched and laid out for nothing.
        check_render_size(
            "wide",
            resolved.css_width as f64,
            resolved.scale,
            MAX_RENDER_WIDTH,
            "Lower width or scale.",
        )?;
        if !resolved.fit_content_height {
            check_render_size(
                "tall",
                resolved.css_height as f64,
                resolved.scale,
                MAX_RENDER_HEIGHT,
                "Lower height or scale.",
            )?;
        }
        Ok(resolved)
    }
}

// ---------------------------------------------------------------------------
// Owned buffers
// ---------------------------------------------------------------------------

/// A decoded RGBA8 image. `cap` is bookkeeping for the Rust allocator: read it,
/// don't write it.
#[repr(C)]
pub struct BlitzImage {
    pub data: *mut u8,
    pub len: usize,
    pub cap: usize,
    pub width: u32,
    pub height: u32,
    /// Bytes per row. Always `width * 4` today, but read it rather than assuming.
    pub stride: u32,
}

impl BlitzImage {
    /// A zeroed image, for initialising an out-parameter before a render call.
    pub fn empty() -> Self {
        Self {
            data: ptr::null_mut(),
            len: 0,
            cap: 0,
            width: 0,
            height: 0,
            stride: 0,
        }
    }
}

impl Default for BlitzImage {
    fn default() -> Self {
        Self::empty()
    }
}

/// Release an image returned by `blitz_render_*`. Idempotent; NULL-safe.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn blitz_image_free(image: *mut BlitzImage) {
    if image.is_null() {
        return;
    }
    let img = unsafe { &mut *image };
    if !img.data.is_null() {
        drop(unsafe { Vec::from_raw_parts(img.data, img.len, img.cap) });
    }
    *img = BlitzImage::empty();
}

// ---------------------------------------------------------------------------
// Context
// ---------------------------------------------------------------------------

/// Owns the tokio runtime that backs sub-resource fetching.
///
/// Creating one of these is expensive (it spawns worker threads), so hold onto
/// it for the process lifetime rather than making one per render. It is safe to
/// call render functions on it from multiple threads; an internal mutex
/// serialises them, because Stylo keeps process-global style state and the
/// documents themselves are not `Sync`.
pub struct BlitzContext {
    runtime: tokio::runtime::Runtime,
    render_lock: Mutex<()>,
}

/// With `rustls-no-provider`, rustls has no default crypto provider and every
/// handshake fails until one is installed. Do it once per process, on the first
/// context creation, rather than in a constructor the caller might never reach.
#[cfg(feature = "tls-ring")]
fn install_crypto_provider() {
    use std::sync::Once;
    static ONCE: Once = Once::new();
    ONCE.call_once(|| {
        // Already-installed is not an error: a host process linking this
        // library may have installed its own provider first, and theirs wins.
        let _ = rustls::crypto::ring::default_provider().install_default();
    });
}

#[cfg(not(feature = "tls-ring"))]
fn install_crypto_provider() {}

/// Create a rendering context. `worker_threads` of 0 lets tokio pick.
/// Returns NULL on failure; call `blitz_last_error_message`.
#[unsafe(no_mangle)]
pub extern "C" fn blitz_context_new(worker_threads: u32) -> *mut BlitzContext {
    clear_error();
    let result = catch_unwind(|| {
        install_crypto_provider();

        let mut builder = tokio::runtime::Builder::new_multi_thread();
        builder.enable_all().thread_name("blitz-net");
        if worker_threads > 0 {
            builder.worker_threads(worker_threads as usize);
        }
        builder.build()
    });

    match result {
        Ok(Ok(runtime)) => Box::into_raw(Box::new(BlitzContext {
            runtime,
            render_lock: Mutex::new(()),
        })),
        Ok(Err(e)) => {
            set_error(format!("failed to start tokio runtime: {e}"));
            ptr::null_mut()
        }
        Err(_) => {
            set_error("panic while creating context");
            ptr::null_mut()
        }
    }
}

/// Shut down a context and join its worker threads. NULL-safe.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn blitz_context_free(ctx: *mut BlitzContext) {
    if ctx.is_null() {
        return;
    }
    let _ = catch_unwind(AssertUnwindSafe(|| {
        drop(unsafe { Box::from_raw(ctx) });
    }));
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

/// Render markup that the caller already has in hand.
///
/// `base_url` may be NULL, in which case relative URLs in the document won't
/// resolve. Writes into `out` on success; `out` is untouched on failure.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn blitz_render_html(
    ctx: *mut BlitzContext,
    html: *const c_char,
    base_url: *const c_char,
    opts: *const BlitzRenderOptions,
    out: *mut BlitzImage,
) -> c_int {
    #[cfg(target_os = "macos")]
    let _pool = AutoreleasePool::new();
    clear_error();
    guard(|| {
        let ctx = require_ctx(ctx)?;
        let out = require_out(out)?;
        let html = cstr(html, "html")?;
        let base = if base_url.is_null() {
            None
        } else {
            Some(cstr(base_url, "base_url")?.to_owned())
        };
        let options = unsafe { ResolvedOptions::from_raw(opts) }?;

        let _lock = ctx.render_lock.lock().unwrap_or_else(|e| e.into_inner());
        let image = render(ctx, html, base, &options)?;
        *out = image;
        Ok(())
    })
}

fn render(
    ctx: &BlitzContext,
    html: &str,
    base_url: Option<String>,
    options: &ResolvedOptions,
) -> Result<BlitzImage, (c_int, String)> {
    // Document creation and resolution are synchronous, but the net provider
    // spawns tasks, so they need to run inside the runtime's context.
    let _enter = ctx.runtime.enter();

    let net = if options.enable_net {
        Some(Arc::new(net::Provider::new(options)?))
    } else {
        None
    };

    let viewport = Viewport::new(
        (options.css_width as f64 * options.scale).round() as u32,
        (options.css_height as f64 * options.scale).round() as u32,
        options.scale as f32,
        options.color_scheme,
    );

    let mut document = HtmlDocument::from_html(
        html,
        DocumentConfig {
            base_url,
            net_provider: net.clone().map(|n| n as _),
            viewport: Some(viewport),
            media_type: Some(options.media_type.clone()),
            ..Default::default()
        },
    );

    // 等待资源请求完成；超时和获取失败交给调用方。
    let deadline = Instant::now() + options.net_timeout;
    loop {
        let settled = net.as_ref().is_none_or(|n| !n.has_pending());
        let started = net.as_ref().map_or(0, |n| n.started());
        document.resolve(0.0);
        // 空闲时开始的一轮 resolve 消费已送达消息，且没有再发起资源请求，才算结算完成。
        if settled
            && net
                .as_ref()
                .is_none_or(|n| !n.has_pending() && n.started() == started)
        {
            break;
        }
        if Instant::now() >= deadline {
            return Err((
                BLITZ_ERR_NETWORK,
                "sub-resource loading timed out".to_owned(),
            ));
        }
        std::thread::sleep(Duration::from_millis(1));
    }

    if let Some(n) = &net {
        let failures = n.failures();
        if !failures.is_empty() {
            return Err((BLITZ_ERR_NETWORK, failures.join("\n")));
        }
    }

    let selection = if let Some(selector) = &options.selector {
        let doc = document.as_ref();
        let id = doc
            .query_selector(selector)
            .map_err(|e| {
                (
                    BLITZ_ERR_INVALID_ARG,
                    format!("invalid selector {selector:?}: {e:?}"),
                )
            })?
            .ok_or_else(|| {
                (
                    BLITZ_ERR_INVALID_ARG,
                    format!("selector {selector:?} did not match an element"),
                )
            })?;
        let rect = doc
            .get_client_bounding_rect(id)
            .filter(|r| r.x >= 0.0 && r.y >= 0.0 && r.width > 0.0 && r.height > 0.0)
            .ok_or_else(|| {
                (
                    BLITZ_ERR_INVALID_ARG,
                    format!("selector {selector:?} has no screenshot area in the document"),
                )
            })?;
        Some(rect)
    } else {
        None
    };

    let content_height = document.as_ref().root_element().final_layout().size.height as f64;
    let mut css_height = if options.fit_content_height {
        content_height.ceil().max(options.css_height as f64)
    } else {
        options.css_height as f64
    };
    let mut css_width = options.css_width as f64;
    if let Some(rect) = &selection {
        css_width = css_width.max((rect.x + rect.width).ceil());
        css_height = css_height.max((rect.y + rect.height).ceil());
    }

    if options.fit_content_height && css_height > options.max_height as f64 {
        return Err((
            BLITZ_ERR_INVALID_ARG,
            format!(
                "document height {css_height} CSS px exceeds max_height {}; page was not cropped",
                options.max_height
            ),
        ));
    }

    // The height follows the content, so only now is it known. Without this,
    // the renderer wraps the height around 65536 and draws a short image.
    check_render_size(
        "tall",
        css_height,
        options.scale,
        MAX_RENDER_HEIGHT,
        "Lower scale, or lower max_height to cut the page short.",
    )?;

    check_render_size(
        "wide",
        css_width,
        options.scale,
        MAX_RENDER_WIDTH,
        "Lower width or scale.",
    )?;
    let render_width = ((css_width * options.scale).round() as u32).max(1);
    let render_height = ((css_height * options.scale).round() as u32).max(1);

    let background = options.background;
    let buffer = render_to_buffer::<VelloCpuImageRenderer, _>(
        |scene| {
            if let Some(color) = background {
                scene.fill(
                    Fill::NonZero,
                    Default::default(),
                    color,
                    Default::default(),
                    &Rect::new(0.0, 0.0, render_width as f64, render_height as f64),
                );
            }
            paint_scene(
                scene,
                document.as_mut(),
                options.scale,
                render_width,
                render_height,
                0,
                0,
            );
        },
        render_width,
        render_height,
    );

    let expected = render_width as usize * render_height as usize * 4;
    if buffer.len() < expected {
        return Err((
            BLITZ_ERR_RENDER,
            format!(
                "renderer produced {} bytes, expected {expected}",
                buffer.len()
            ),
        ));
    }

    // 元素边界按物理像素取整，与 Go 手动裁剪的坐标规则保持一致。
    let (buffer, width, height) = if let Some(rect) = selection {
        let x = (rect.x * options.scale).round() as u32;
        let y = (rect.y * options.scale).round() as u32;
        let right = ((rect.x + rect.width) * options.scale).round() as u32;
        let bottom = ((rect.y + rect.height) * options.scale).round() as u32;
        if right <= x || bottom <= y {
            return Err((
                BLITZ_ERR_INVALID_ARG,
                "selector has no area at this scale".to_owned(),
            ));
        }
        let width = right - x;
        let height = bottom - y;
        let mut cropped = Vec::with_capacity(width as usize * height as usize * 4);
        for row in y..bottom {
            let start = (row as usize * render_width as usize + x as usize) * 4;
            cropped.extend_from_slice(&buffer[start..start + width as usize * 4]);
        }
        (cropped, width, height)
    } else {
        (buffer, render_width, render_height)
    };
    let mut buffer = std::mem::ManuallyDrop::new(buffer);
    Ok(BlitzImage {
        data: buffer.as_mut_ptr(),
        len: buffer.len(),
        cap: buffer.capacity(),
        width,
        height,
        stride: width * 4,
    })
}

// ---------------------------------------------------------------------------
// Boundary helpers
// ---------------------------------------------------------------------------

/// Runs `f`, converting `Err` into a status code and a thread-local message,
/// and converting a panic into `BLITZ_ERR_PANIC`. Unwinding into C is UB, so
/// every entry point goes through here.
fn guard<F>(f: F) -> c_int
where
    F: FnOnce() -> Result<(), (c_int, String)>,
{
    match catch_unwind(AssertUnwindSafe(f)) {
        Ok(Ok(())) => BLITZ_OK,
        Ok(Err((code, msg))) => {
            set_error(msg);
            code
        }
        Err(payload) => {
            let msg = payload
                .downcast_ref::<&str>()
                .map(|s| (*s).to_owned())
                .or_else(|| payload.downcast_ref::<String>().cloned())
                .unwrap_or_else(|| "panic in blitz".to_owned());
            set_error(format!("panic: {msg}"));
            BLITZ_ERR_PANIC
        }
    }
}

fn require_ctx(ctx: *mut BlitzContext) -> Result<&'static BlitzContext, (c_int, String)> {
    if ctx.is_null() {
        return Err((BLITZ_ERR_INVALID_ARG, "context is NULL".to_owned()));
    }
    Ok(unsafe { &*ctx })
}

fn require_out(out: *mut BlitzImage) -> Result<&'static mut BlitzImage, (c_int, String)> {
    if out.is_null() {
        return Err((BLITZ_ERR_INVALID_ARG, "out is NULL".to_owned()));
    }
    Ok(unsafe { &mut *out })
}

fn cstr<'a>(p: *const c_char, name: &str) -> Result<&'a str, (c_int, String)> {
    if p.is_null() {
        return Err((BLITZ_ERR_INVALID_ARG, format!("{name} is NULL")));
    }
    unsafe { CStr::from_ptr(p) }
        .to_str()
        .map_err(|_| (BLITZ_ERR_INVALID_UTF8, format!("{name} is not valid UTF-8")))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_limits_are_inclusive() {
        assert!(check_render_size("tall", 65532.0, 1.0, MAX_RENDER_HEIGHT, "").is_ok());
        assert!(check_render_size("tall", 32766.0, 2.0, MAX_RENDER_HEIGHT, "").is_ok());
        assert!(check_render_size("wide", 65408.0, 1.0, MAX_RENDER_WIDTH, "").is_ok());

        let (code, msg) =
            check_render_size("tall", 65533.0, 1.0, MAX_RENDER_HEIGHT, "Lower scale.").unwrap_err();
        assert_eq!(code, BLITZ_ERR_INVALID_ARG);
        assert!(msg.contains("65533 pixels tall"), "{msg}");
        assert!(msg.contains("at most 65532 pixels tall"), "{msg}");
        assert!(msg.ends_with("Lower scale."), "{msg}");
        assert!(check_render_size("tall", 32767.0, 2.0, MAX_RENDER_HEIGHT, "").is_err());

        let (_, msg) = check_render_size("wide", 65409.0, 1.0, MAX_RENDER_WIDTH, "").unwrap_err();
        assert!(msg.contains("at most 65408 pixels wide"), "{msg}");
    }

    #[test]
    fn the_message_says_what_the_caller_asked_for() {
        // The case iv reported: a document of 36257 CSS px at scale 2.
        let (_, msg) = check_render_size("tall", 36257.0, 2.0, MAX_RENDER_HEIGHT, "").unwrap_err();
        assert!(msg.contains("72514 pixels tall"), "{msg}");
        assert!(msg.contains("36257 CSS px at scale 2"), "{msg}");
    }

    #[test]
    fn options_that_are_too_wide_are_refused_before_any_work() {
        let wide = BlitzRenderOptions {
            width: 40000,
            scale: 2.0,
            ..Default::default()
        };
        let err = unsafe { ResolvedOptions::from_raw(&wide) }.err().unwrap();
        assert_eq!(err.0, BLITZ_ERR_INVALID_ARG);
        assert!(err.1.contains("pixels wide"), "{}", err.1);

        // A height that follows the content is checked after layout instead.
        let tall = |fit_content_height| BlitzRenderOptions {
            height: 40000,
            scale: 2.0,
            fit_content_height,
            ..Default::default()
        };
        assert!(unsafe { ResolvedOptions::from_raw(&tall(1)) }.is_ok());
        let err = unsafe { ResolvedOptions::from_raw(&tall(0)) }
            .err()
            .unwrap();
        assert!(err.1.contains("pixels tall"), "{}", err.1);
    }
}
