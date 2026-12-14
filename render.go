// Package htmlrender 提供 HTML 文档的共享渲染生命周期与图片输出。
//
// [Request] 携带 HTML、Markdown 和随包资源，[Renderer] 通过显式登记的 [Engine]
// 完成布局并返回 [Result]。[AssetsFromFS] 读取素材，[MarkdownToHTML] 生成静态 HTML。
package htmlrender

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"sync"
	"time"
)

// EngineName 标识调用方选择、Renderer 登记的渲染引擎。
type EngineName string

// Format 标识输出图片的编码。
type Format string

// EngineState 标识引擎的初始化与运行状态。
type EngineState string

const (
	// Version 标识渲染库、CLI 与 HTTP 服务的产品版本。
	Version = "0.1.0"

	// Blitz 使用静态 HTML/CSS 的 CPU 渲染引擎。
	Blitz EngineName = "blitz"
	// Chromium 使用浏览器布局与 JavaScript。
	Chromium EngineName = "chromium"

	// PNG 指定 PNG 编码。
	PNG Format = "png"
	// JPEG 指定 JPEG 编码。
	JPEG Format = "jpeg"

	// EngineIdle 标识引擎尚未初始化。
	EngineIdle EngineState = "idle"
	// EngineStarting 标识引擎正在初始化。
	EngineStarting EngineState = "starting"
	// EngineReady 标识引擎已完成初始化。
	EngineReady EngineState = "ready"
	// EngineFailed 标识引擎初始化或运行失败。
	EngineFailed EngineState = "failed"

	// DefaultViewportWidth 指定省略宽度时的 CSS 像素数。
	DefaultViewportWidth = 800
	// DefaultViewportHeight 指定省略高度时的 CSS 像素数。
	DefaultViewportHeight = 720
	// DefaultJPEGQuality 指定省略 JPEG 质量时的编码质量。
	DefaultJPEGQuality = 90
	// DefaultResourceTimeout 指定省略资源期限时的加载期限。
	DefaultResourceTimeout = 10 * time.Second
)

// MediaType 返回编码对应的 HTTP 媒体类型；未知编码返回空字符串。
func (f Format) MediaType() string {
	switch f {
	case PNG:
		return "image/png"
	case JPEG:
		return "image/jpeg"
	default:
		return ""
	}
}

const maximumJPEGQuality = 100

// ErrClosed 标识 Renderer 已进入关闭过程。
var ErrClosed = errors.New("renderer is closed")

// InputError 保留调用方可以修正的输入错误及其原因链。
type InputError struct {
	Cause error // 构造时提供实际错误；通过 Unwrap 保留原始错误类型。
}

// Error 返回输入校验的完整原因。
func (e *InputError) Error() string { return e.Cause.Error() }

// Unwrap 返回输入校验失败的原始原因。
func (e *InputError) Unwrap() error { return e.Cause }

// Rect 以 CSS 像素指定文档中的矩形。
type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Options 指定 CSS 像素尺寸、截图区域与编码；DeviceScaleFactor 决定输出像素数。
// ViewportOnly 为 false 时整页输出，true 时输出固定 viewport。
type Options struct {
	ViewportWidth     int     `json:"viewport_width,omitempty"`
	ViewportHeight    int     `json:"viewport_height,omitempty"`
	DeviceScaleFactor float64 `json:"device_scale_factor,omitempty"`
	ViewportOnly      bool    `json:"viewport_only,omitempty"`
	Clip              *Rect   `json:"clip,omitempty"`
	Selector          string  `json:"selector,omitempty"` // 第一个匹配元素的边界，与 Clip 互斥。
	Format            Format  `json:"format,omitempty"`
	JPEGQuality       int     `json:"jpeg_quality,omitempty"`
	Transparent       bool    `json:"transparent,omitempty"`
	// ResourceTimeout 必须为整毫秒；JSON 以 resource_timeout_ms 毫秒整数传递。
	ResourceTimeout time.Duration `json:"-"`
}

// plainOptions 去掉 Options 的 JSON 方法，供其编解码复用字段标签。
type plainOptions Options

type optionsJSON struct {
	plainOptions
	ResourceTimeoutMilliseconds int64 `json:"resource_timeout_ms,omitempty"`
}

// MarshalJSON 将 ResourceTimeout 编码为毫秒整数。
func (o Options) MarshalJSON() ([]byte, error) {
	if o.ResourceTimeout%time.Millisecond != 0 {
		return nil, fmt.Errorf("resource timeout %s is not a whole number of milliseconds", o.ResourceTimeout)
	}
	return json.Marshal(optionsJSON{plainOptions(o), o.ResourceTimeout.Milliseconds()})
}

// UnmarshalJSON 拒绝未知字段，并将 resource_timeout_ms 还原为 ResourceTimeout。
func (o *Options) UnmarshalJSON(data []byte) error {
	var decoded optionsJSON
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	// 先限定范围再换算，避免毫秒乘法溢出成看似有效的期限。
	if decoded.ResourceTimeoutMilliseconds < 0 || decoded.ResourceTimeoutMilliseconds > math.MaxUint32 {
		return errors.New("resource_timeout_ms must fit a positive uint32")
	}
	*o = Options(decoded.plainOptions)
	o.ResourceTimeout = time.Duration(decoded.ResourceTimeoutMilliseconds) * time.Millisecond
	return nil
}

// Request 选择 HTML 或 Markdown，并携带跨机可用的资源和渲染选项。
type Request struct {
	HTML       string            `json:"html,omitempty"`
	Markdown   string            `json:"markdown,omitempty"`
	Restricted bool              `json:"restricted,omitempty"` // 禁用页面脚本与外部资源；仅允许内联 data: 图片和字体。
	BaseURL    string            `json:"base_url,omitempty"`
	Assets     map[string][]byte `json:"assets,omitempty"` // 相对路径到文件内容；与 BaseURL 互斥。
	Engine     EngineName        `json:"engine,omitempty"`
	Options    Options           `json:"options,omitempty"`
}

// Result 持有调用方所有的图片字节、物理像素尺寸和实际使用的引擎。
type Result struct {
	ImageBytes []byte
	MediaType  string
	Width      int
	Height     int
	Engine     EngineName
	Duration   time.Duration
}

// Page 携带已完成 Markdown 转换、默认值补齐和输入校验的引擎输入。
type Page struct {
	HTML    string
	BaseURL string
	Options Options
}

// Engine 返回整页、viewport 或 Selector 指定的图像；手动裁剪和编码由 Renderer 完成。
// 实现可额外提供 Err() error，供 Renderer.Status 读取运行期间的故障。
// 受限请求只调用显式实现的 RenderRestricted(context.Context, Page) (image.Image, error)。
type Engine interface {
	// Render 读取页面资源并返回所选页面区域的图像。
	Render(context.Context, Page) (image.Image, error)
	// Close 释放引擎拥有的资源。
	Close() error
}

// EngineConfig 配置引擎构造函数及并发数；Concurrency 为零时为 1。
type EngineConfig struct {
	New         func() (Engine, error)
	Concurrency int
}

// Config 登记可用引擎；DefaultEngine 为空时使用 Blitz。
type Config struct {
	DefaultEngine EngineName
	Engines       map[EngineName]EngineConfig
}

// EngineStatus 提供引擎状态及已初始化的并发数；初始化完成前 Concurrency 为零。
type EngineStatus struct {
	State       EngineState `json:"state"`
	Concurrency int         `json:"concurrency"`
	Error       string      `json:"error,omitempty"`
}

// pool 按登记的并发数持有同一引擎的实例，并延迟到首次使用时初始化。
type pool struct {
	config              EngineConfig
	once                sync.Once
	available           chan Engine
	engines             []Engine
	initializationError error
	mutex               sync.Mutex
	status              EngineStatus
}

func (p *pool) init() error {
	// 初始化状态和资源只发布一次；失败时关闭已创建的引擎实例。
	p.once.Do(func() {
		p.mutex.Lock()
		p.status.State = EngineStarting
		p.mutex.Unlock()
		p.available = make(chan Engine, p.config.Concurrency)
		for range p.config.Concurrency {
			engine, err := p.config.New()
			if err != nil {
				p.initializationError = err
				for _, started := range p.engines {
					p.initializationError = errors.Join(p.initializationError, started.Close())
				}
				p.engines = nil
				break
			}
			p.engines = append(p.engines, engine)
			p.available <- engine
		}
		p.mutex.Lock()
		defer p.mutex.Unlock()
		if p.initializationError != nil {
			p.status.State, p.status.Error = EngineFailed, p.initializationError.Error()
		} else {
			p.status.State, p.status.Concurrency = EngineReady, len(p.engines)
		}
	})
	return p.initializationError
}

// Renderer 可被多个 goroutine 共享。Close 等待已进入的任务释放资源。
type Renderer struct {
	defaultEngine EngineName
	pools         map[EngineName]*pool
	mutex         sync.Mutex
	closed        bool
	active        sync.WaitGroup
	closeOnce     sync.Once
	closeError    error
}

// New 创建延迟初始化引擎的 Renderer，由宿主共享并在退出时关闭。
func New(config Config) (*Renderer, error) {
	if config.DefaultEngine == "" {
		config.DefaultEngine = Blitz
	}
	r := &Renderer{defaultEngine: config.DefaultEngine, pools: make(map[EngineName]*pool)}
	for name, cfg := range config.Engines {
		if cfg.New == nil {
			return nil, fmt.Errorf("engine %s: constructor is required", name)
		}
		if cfg.Concurrency == 0 {
			cfg.Concurrency = 1
		}
		if cfg.Concurrency < 1 {
			return nil, fmt.Errorf("engine %s: concurrency must be positive", name)
		}
		r.pools[name] = &pool{config: cfg, status: EngineStatus{State: EngineIdle}}
	}
	if r.pools[config.DefaultEngine] == nil {
		return nil, fmt.Errorf("default engine %q is not registered", config.DefaultEngine)
	}
	return r, nil
}

func (r *Renderer) begin(name EngineName) (*pool, EngineName, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.closed {
		return nil, name, ErrClosed
	}
	if name == "" {
		name = r.defaultEngine
	}
	p, ok := r.pools[name]
	if !ok {
		return nil, name, &InputError{Cause: fmt.Errorf("unknown engine %q", name)}
	}
	// 登记任务与关闭准入共用同一把锁，Close 开始等待后不会再加入任务。
	r.active.Add(1)
	return p, name, nil
}

// Warmup 提前初始化指定引擎；name 为空时使用配置的默认引擎。
func (r *Renderer) Warmup(name EngineName) error {
	p, _, err := r.begin(name)
	if err != nil {
		return err
	}
	defer r.active.Done()
	return p.init()
}

// Status 返回独立的引擎状态快照，并读取引擎可选的 Err 方法反映运行故障。
func (r *Renderer) Status() map[EngineName]EngineStatus {
	states := make(map[EngineName]EngineStatus, len(r.pools))
	for name, p := range r.pools {
		p.mutex.Lock()
		status := p.status
		p.mutex.Unlock()
		if status.State == EngineReady {
			for _, engine := range p.engines {
				if health, ok := engine.(interface{ Err() error }); ok {
					if err := health.Err(); err != nil {
						status.State, status.Error = EngineFailed, err.Error()
						break
					}
				}
			}
		}
		states[name] = status
	}
	return states
}

// Render 排队取得空闲引擎实例，完成资源加载、渲染和编码后释放本次资源。
func (r *Renderer) Render(ctx context.Context, request Request) (result Result, returnErr error) {
	// 1. 在任务准入前完成请求校验，保留调用方传入的取消状态。
	started := time.Now()
	page, err := prepare(request)
	if err != nil {
		return Result{}, err
	}
	p, name, err := r.begin(request.Engine)
	if err != nil {
		return Result{}, err
	}
	defer r.active.Done()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := p.init(); err != nil {
		return Result{}, fmt.Errorf("%s initialization: %w", name, err)
	}
	var engine Engine

	// 2. 排队可取消；取得引擎实例后，每条退出路径都会归还它。
	select {
	case engine = <-p.available:
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	defer func() { p.available <- engine }()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	// 3. 资源服务覆盖整个引擎调用；引擎结束后才释放本次请求的素材。
	if len(request.Assets) != 0 {
		baseURL, closeAssets, err := serveAssets(request.Assets)
		if err != nil {
			return Result{}, err
		}
		defer func() { returnErr = errors.Join(returnErr, closeAssets()) }()
		page.BaseURL = baseURL
	}
	render := engine.Render
	if request.Restricted {
		restricted, ok := engine.(interface {
			RenderRestricted(context.Context, Page) (image.Image, error)
		})
		if !ok {
			return Result{}, &InputError{Cause: fmt.Errorf("engine %q does not support restricted rendering", name)}
		}
		render = restricted.RenderRestricted
	}
	img, err := render(ctx, page)
	if err != nil {
		return Result{}, errors.Join(ctx.Err(), fmt.Errorf("%s render: %w", name, err))
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	// 4. 统一裁剪和编码，让本地与远程调用获得相同的结果含义。
	result, err = encode(img, page.Options)
	if err != nil {
		return Result{}, err
	}
	result.Engine, result.Duration = name, time.Since(started)
	return result, nil
}

// Close 等待已进入的任务结束，关闭所有已初始化的引擎实例。
func (r *Renderer) Close() error {
	r.closeOnce.Do(func() {
		r.mutex.Lock()
		r.closed = true
		r.mutex.Unlock()
		r.active.Wait()
		for _, p := range r.pools {
			for _, engine := range p.engines {
				r.closeError = errors.Join(r.closeError, engine.Close())
			}
		}
	})
	return r.closeError
}

func prepare(request Request) (Page, error) {
	fail := func(message string) (Page, error) { return Page{}, &InputError{Cause: errors.New(message)} }
	if (request.HTML == "") == (request.Markdown == "") {
		return fail("provide exactly one of html or markdown")
	}
	if request.Restricted && (request.BaseURL != "" || len(request.Assets) != 0) {
		return fail("restricted rendering forbids base_url and assets")
	}
	if len(request.Assets) != 0 && request.BaseURL != "" {
		return fail("choose assets or base_url")
	}
	if err := validateAssets(request.Assets); err != nil {
		return Page{}, err
	}
	opts := request.Options
	if opts.Selector != "" && opts.Clip != nil {
		return fail("choose selector or clip")
	}
	if opts.ViewportWidth == 0 {
		opts.ViewportWidth = DefaultViewportWidth
	}
	if opts.ViewportHeight == 0 {
		opts.ViewportHeight = DefaultViewportHeight
	}
	if opts.DeviceScaleFactor == 0 {
		opts.DeviceScaleFactor = 1
	}
	if opts.Format == "" {
		opts.Format = PNG
	}
	if opts.JPEGQuality == 0 {
		opts.JPEGQuality = DefaultJPEGQuality
	}
	if opts.ResourceTimeout == 0 {
		opts.ResourceTimeout = DefaultResourceTimeout
	}
	if opts.ViewportWidth < 1 || opts.ViewportHeight < 1 {
		return fail("viewport dimensions must be positive")
	}
	if !finite(opts.DeviceScaleFactor) || opts.DeviceScaleFactor <= 0 {
		return fail("device_scale_factor must be finite and positive")
	}
	if opts.Format != PNG && opts.Format != JPEG {
		return fail("format must be png or jpeg")
	}
	if opts.JPEGQuality < 1 || opts.JPEGQuality > maximumJPEGQuality {
		return fail("jpeg_quality must be between 1 and 100")
	}
	// 引擎以 uint32 毫秒接收期限，本地与 JSON 调用遵循同一范围。
	if opts.ResourceTimeout < time.Millisecond || opts.ResourceTimeout%time.Millisecond != 0 || opts.ResourceTimeout.Milliseconds() > math.MaxUint32 {
		return fail("resource timeout must be whole milliseconds within a positive uint32")
	}
	if clip := opts.Clip; clip != nil {
		if !finite(clip.X) || !finite(clip.Y) || !finite(clip.Width) || !finite(clip.Height) || clip.X < 0 || clip.Y < 0 || clip.Width <= 0 || clip.Height <= 0 {
			return fail("clip requires nonnegative x/y and positive finite width/height")
		}
	}
	markup := request.HTML
	if request.Markdown != "" {
		var err error
		markup, err = MarkdownToHTML(request.Markdown)
		if err != nil {
			return Page{}, err
		}
	}
	if strings.ContainsRune(markup, 0) || strings.ContainsRune(request.BaseURL, 0) || strings.ContainsRune(opts.Selector, 0) {
		return fail("html, base_url and selector must not contain NUL bytes")
	}
	return Page{HTML: markup, BaseURL: request.BaseURL, Options: opts}, nil
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func encode(img image.Image, opts Options) (Result, error) {
	if clip := opts.Clip; clip != nil {
		values := []float64{clip.X * opts.DeviceScaleFactor, clip.Y * opts.DeviceScaleFactor, (clip.X + clip.Width) * opts.DeviceScaleFactor, (clip.Y + clip.Height) * opts.DeviceScaleFactor}
		for _, value := range values {
			if !finite(value) || value >= float64(math.MaxInt) {
				return Result{}, &InputError{Cause: errors.New("clip exceeds pixel coordinate range")}
			}
		}
		bounds := image.Rect(int(math.Round(values[0])), int(math.Round(values[1])), int(math.Round(values[2])), int(math.Round(values[3])))
		if bounds.Empty() || !bounds.In(img.Bounds()) {
			return Result{}, &InputError{Cause: fmt.Errorf("clip %v is outside rendered image %v", bounds, img.Bounds())}
		}
		cropped := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		draw.Draw(cropped, cropped.Bounds(), img, bounds.Min, draw.Src)
		img = cropped
	}
	var data bytes.Buffer
	var err error
	if opts.Format == JPEG {
		flat := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		draw.Draw(flat, flat.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.Draw(flat, flat.Bounds(), img, img.Bounds().Min, draw.Over)
		err = jpeg.Encode(&data, flat, &jpeg.Options{Quality: opts.JPEGQuality})
	} else {
		err = png.Encode(&data, img)
	}
	if err != nil {
		return Result{}, fmt.Errorf("encode %s: %w", opts.Format, err)
	}
	return Result{ImageBytes: data.Bytes(), MediaType: opts.Format.MediaType(), Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}, nil
}
