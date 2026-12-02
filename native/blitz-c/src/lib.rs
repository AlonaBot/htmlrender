//! 提供 HTML 渲染、RGBA 缓冲区与线程本地错误的 Blitz C ABI。
//!
//! Go 负责 Markdown 转换和图片编码；[BlitzContext] 持有 tokio runtime 与渲染锁。
//! FFI 渲染入口将 panic 转成 BLITZ_ERR_PANIC，资源结算受调用方期限约束。
//! 返回 C 的分配由对应 blitz_*_free 释放，宿主显式管理 Context 生命周期。

// C ABI 的指针与生命周期前提统一维护在 blitz.h，Rust 入口引用同一契约。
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

const DEFAULT_VIEWPORT_WIDTH: u32 = 1200;
const DEFAULT_VIEWPORT_HEIGHT: u32 = 800;
const DEFAULT_MAX_HEIGHT: u32 = 4000;
const DEFAULT_NETWORK_TIMEOUT_MILLISECONDS: u32 = 10_000;
const DEFAULT_BACKGROUND_RGBA: u32 = 0xFFFF_FFFF;
const RGBA_CHANNELS: u32 = 4;
const ASSET_POLL_INTERVAL: Duration = Duration::from_millis(1);

// C ABI 状态码。

/// BLITZ_OK 标识调用成功。
pub const BLITZ_OK: c_int = 0;
/// BLITZ_ERR_INVALID_ARG 标识输入参数无效。
pub const BLITZ_ERR_INVALID_ARG: c_int = -1;
/// BLITZ_ERR_INVALID_UTF8 标识字符串包含无效 UTF-8。
pub const BLITZ_ERR_INVALID_UTF8: c_int = -2;
/// BLITZ_ERR_NETWORK 标识资源获取失败。
pub const BLITZ_ERR_NETWORK: c_int = -4;
/// BLITZ_ERR_RENDER 标识像素输出失败。
pub const BLITZ_ERR_RENDER: c_int = -6;
/// BLITZ_ERR_PANIC 标识 FFI 内部拦截的 panic。
pub const BLITZ_ERR_PANIC: c_int = -7;

// CPU 渲染器的物理像素上限。

/// MAX_RENDER_WIDTH 限定单次渲染的最大物理宽度。
pub const MAX_RENDER_WIDTH: u32 = 65408;

/// MAX_RENDER_HEIGHT 限定单次渲染的最大物理高度。
pub const MAX_RENDER_HEIGHT: u32 = 65532;

// 检查缩放取整后的物理尺寸，并保留请求尺寸与可调整项。
// CPU 渲染器按 u16 计数：超过 65535 会回绕；瓦片向上对齐又收紧了上限。
// 高度瓦片为 4 行，65532 可渲染、65533 失败；宽度实测 65408 成功、65409 失败，
// 对应 128 列对齐。必须在绘制前拒绝超限，避免静默生成短图或触发上游 panic。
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

// 错误字符串与调用线程绑定，下一次调用替换其内容。

thread_local! {
    static LAST_ERROR: std::cell::RefCell<Option<CString>> =
        const { std::cell::RefCell::new(None) };
}

fn set_error(message: impl AsRef<str>) {
    // C 字符串以 NUL 结尾；转义内部 NUL 以保留完整错误内容。
    let escaped = message.as_ref().replace('\0', "\\0");
    let message = CString::new(escaped).expect("NUL bytes were escaped");
    LAST_ERROR.with(|slot| *slot.borrow_mut() = Some(message));
}

fn clear_error() {
    LAST_ERROR.with(|slot| *slot.borrow_mut() = None);
}

/// blitz_last_error_message 返回调用线程最近一次失败的错误指针。
///
/// 无错误时返回 NULL；内存由库持有，下一次 blitz_* 调用后失效，宿主按需复制。
#[unsafe(no_mangle)]
pub extern "C" fn blitz_last_error_message() -> *const c_char {
    LAST_ERROR.with(|slot| match slot.borrow().as_ref() {
        Some(c) => c.as_ptr(),
        None => ptr::null(),
    })
}

// C ABI 渲染选项。

/// BLITZ_COLOR_SCHEME_LIGHT 选择浅色方案。
pub const BLITZ_COLOR_SCHEME_LIGHT: u32 = 0;
/// BLITZ_COLOR_SCHEME_DARK 选择深色方案。
pub const BLITZ_COLOR_SCHEME_DARK: u32 = 1;

/// BLITZ_MEDIA_TYPE_SCREEN 应用截图默认的 @media screen 样式。
pub const BLITZ_MEDIA_TYPE_SCREEN: u8 = 0;
/// BLITZ_MEDIA_TYPE_PRINT 应用 @media print 样式；布局仍为单页。
pub const BLITZ_MEDIA_TYPE_PRINT: u8 = 1;

/// BlitzRenderOptions 按 blitz.h 布局传递原生渲染选项。
#[repr(C)]
#[derive(Clone, Copy)]
pub struct BlitzRenderOptions {
    /// CSS 像素宽度；0 使用 DEFAULT_VIEWPORT_WIDTH。
    pub width: u32,
    /// CSS 像素最小高度；0 使用 DEFAULT_VIEWPORT_HEIGHT。
    pub height: u32,
    /// 物理像素缩放；小于等于零使用 1.0。
    pub scale: f32,
    /// 缩放前的 CSS 像素高度上限；0 使用 DEFAULT_MAX_HEIGHT。
    pub max_height: u32,
    /// 取 BLITZ_COLOR_SCHEME_*，其他值按浅色处理。
    pub color_scheme: u32,
    /// 文档底色，格式为 0xRRGGBBAA；alpha 为零时保留透明缓冲区。
    pub background_rgba: u32,
    /// 子资源结算期限，单位为毫秒；0 使用 DEFAULT_NETWORK_TIMEOUT_MILLISECONDS。
    pub net_timeout_ms: u32,
    /// NUL 结尾的 User-Agent；NULL 使用 DEFAULT_USER_AGENT。
    pub user_agent: *const c_char,
    /// 零关闭图片、样式和字体等子资源获取。
    pub enable_net: u8,
    /// 非零时随文档扩展高度，零时固定为 height。
    pub fit_content_height: u8,
    /// 取 BLITZ_MEDIA_TYPE_*；print 应用打印样式，@page 与 page-break-* 仍被略过。
    pub media_type: u8,
    /// 保留 ABI 对齐位置，宿主置零。
    pub _reserved: [u8; 1],
    /// NULL 截取页面；其他值截取首个匹配元素。
    pub selector: *const c_char,
}

impl Default for BlitzRenderOptions {
    fn default() -> Self {
        Self {
            width: DEFAULT_VIEWPORT_WIDTH,
            height: DEFAULT_VIEWPORT_HEIGHT,
            scale: 1.0,
            max_height: DEFAULT_MAX_HEIGHT,
            color_scheme: BLITZ_COLOR_SCHEME_LIGHT,
            background_rgba: DEFAULT_BACKGROUND_RGBA,
            net_timeout_ms: DEFAULT_NETWORK_TIMEOUT_MILLISECONDS,
            user_agent: ptr::null(),
            enable_net: 1,
            fit_content_height: 1,
            media_type: BLITZ_MEDIA_TYPE_SCREEN,
            _reserved: [0; 1],
            selector: ptr::null(),
        }
    }
}

/// blitz_render_options_default 返回带有明确默认值的 C ABI 选项。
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
    /// opts 为 NULL 或指向有效 BlitzRenderOptions；user_agent、selector 为 NULL
    /// 或在本次调用期间有效的 NUL 结尾字符串。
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
            css_width: if raw.width == 0 {
                DEFAULT_VIEWPORT_WIDTH
            } else {
                raw.width
            },
            css_height: if raw.height == 0 {
                DEFAULT_VIEWPORT_HEIGHT
            } else {
                raw.height
            },
            scale: if raw.scale <= 0.0 {
                1.0
            } else {
                raw.scale as f64
            },
            max_height: if raw.max_height == 0 {
                DEFAULT_MAX_HEIGHT
            } else {
                raw.max_height
            },
            color_scheme: match raw.color_scheme {
                BLITZ_COLOR_SCHEME_DARK => ColorScheme::Dark,
                _ => ColorScheme::Light,
            },
            background,
            net_timeout: Duration::from_millis(if raw.net_timeout_ms == 0 {
                u64::from(DEFAULT_NETWORK_TIMEOUT_MILLISECONDS)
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

        // 固定区域的尺寸在取资源前已知，提前拒绝超限请求。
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

// 返回宿主的原生图像由库释放。

/// BlitzImage 持有 RGBA8 行优先像素及 Rust 分配信息。
///
/// 宿主只读像素，通过 blitz_image_free 释放；len 与 cap 保留原始分配值。
#[repr(C)]
pub struct BlitzImage {
    pub data: *mut u8,
    pub len: usize,
    pub cap: usize,
    pub width: u32,
    pub height: u32,
    /// 每行字节数，当前为 width * RGBA_CHANNELS；宿主读取此字段定位下一行。
    pub stride: u32,
}

impl BlitzImage {
    /// empty 创建可写入渲染结果的空图像。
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

/// blitz_image_free 释放返回的原生图像；NULL 和已释放图像保持空状态。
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

// Context 持有子资源 runtime，渲染调用在同一 Context 内串行执行。

/// BlitzContext 持有子资源获取的 tokio runtime 与串行渲染锁。
///
/// Context 创建会启动线程，宿主在生命周期内复用它。锁使同一 Context 的多线程调用
/// 依次执行；Stylo 使用进程样式状态，文档自身也未实现 Sync。
pub struct BlitzContext {
    runtime: tokio::runtime::Runtime,
    render_lock: Mutex<()>,
}

// rustls-no-provider 需要进程级密码提供者，在首次创建 Context 时安装。
#[cfg(feature = "tls-ring")]
fn install_crypto_provider() {
    use std::sync::Once;
    static ONCE: Once = Once::new();
    ONCE.call_once(|| {
        // 宿主可能已安装自己的提供者，保留它；install_default 的 Err 表示已有提供者。
        let _ = rustls::crypto::ring::default_provider().install_default();
    });
}

#[cfg(not(feature = "tls-ring"))]
fn install_crypto_provider() {}

/// blitz_context_new 创建渲染 Context；worker_threads 为零时由 tokio 选择线程数。
/// 失败返回 NULL，原因通过 blitz_last_error_message 读取。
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

/// blitz_context_free 关闭 Context 并等待工作线程退出；NULL 保持空状态。
#[unsafe(no_mangle)]
pub unsafe extern "C" fn blitz_context_free(ctx: *mut BlitzContext) {
    if ctx.is_null() {
        return;
    }
    let _ = catch_unwind(AssertUnwindSafe(|| {
        drop(unsafe { Box::from_raw(ctx) });
    }));
}

// HTML 渲染与 RGBA 输出。

/// blitz_render_html 渲染调用方提供的 HTML，成功时写入 out，失败时保留原 out。
///
/// base_url 可为 NULL，此时相对资源没有解析基址。指针与生命周期前提见 blitz.h。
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
    // 1. 文档结算同步执行，资源任务在 Context 的 runtime 中启动。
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

    // 2. 等待资源结算，将期限与获取失败完整交给调用方。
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
        std::thread::sleep(ASSET_POLL_INTERVAL);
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

    // 高度随内容确定，在绘制前校验，避免 u16 回绕后输出短图。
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

    // 3. 按布局后的真实尺寸绘制，输出完整 RGBA 缓冲区。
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

    let expected = render_width as usize * render_height as usize * RGBA_CHANNELS as usize;
    if buffer.len() < expected {
        return Err((
            BLITZ_ERR_RENDER,
            format!(
                "renderer produced {} bytes, expected {expected}",
                buffer.len()
            ),
        ));
    }

    // 4. 元素边界按物理像素取整，与 Go 手动裁剪的坐标规则保持一致。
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
        let mut cropped =
            Vec::with_capacity(width as usize * height as usize * RGBA_CHANNELS as usize);
        for row in y..bottom {
            let start =
                (row as usize * render_width as usize + x as usize) * RGBA_CHANNELS as usize;
            cropped
                .extend_from_slice(&buffer[start..start + width as usize * RGBA_CHANNELS as usize]);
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
        stride: width * RGBA_CHANNELS,
    })
}

// FFI 输入校验与 panic 转换。

// 将错误转为状态码和线程本地消息，将 panic 转成 BLITZ_ERR_PANIC，阻止跨 C 展开。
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
        // 复现 36257 CSS px 文档在 scale=2 时触发的物理高度错误。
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

        // 随内容扩展的高度在布局完成后校验。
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
