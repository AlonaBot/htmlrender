// Package htmlrender 提供 HTML 文档的共享渲染生命周期与图片输出。
//
// [Request] 携带 HTML、Markdown 和随包资源，[Renderer] 通过显式登记的 [Backend]
// 完成布局并返回 [Result]。[AssetsFromFS] 读取素材，[MarkdownHTML] 生成静态 HTML。
package htmlrender

import (
	"bytes"
	"context"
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

const (
	// Blitz 使用静态 HTML/CSS 的 CPU 渲染引擎。
	Blitz = "blitz"
	// Chromium 使用浏览器布局与 JavaScript。
	Chromium = "chromium"
)

// ErrClosed 标识 Renderer 已进入关闭过程。
var ErrClosed = errors.New("renderer is closed")

// InputError 表示调用方可以修正的输入错误。
type InputError struct{ Message string }

// Error 返回输入校验的完整原因。
func (e *InputError) Error() string { return e.Message }

// Rect 以 CSS 像素指定文档中的矩形。
type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Options 的尺寸和 Clip 使用 CSS 像素；DPR 决定输出像素数。
// FullPage 为 nil 时整页输出，false 时输出固定 viewport。
type Options struct {
	Width             int     `json:"viewport_width,omitempty"`
	Height            int     `json:"viewport_height,omitempty"`
	DPR               float64 `json:"device_scale_factor,omitempty"`
	FullPage          *bool   `json:"full_page,omitempty"`
	Clip              *Rect   `json:"clip,omitempty"`
	Selector          string  `json:"selector,omitempty"` // 第一个匹配元素的边界，与 Clip 互斥。
	Format            string  `json:"type,omitempty"`
	Quality           int     `json:"quality,omitempty"`
	OmitBackground    bool    `json:"omit_background,omitempty"`
	ResourceTimeoutMS int     `json:"resource_timeout_ms,omitempty"`
}

// Request 选择 HTML 或 Markdown，并携带跨机可用的资源和渲染选项。
type Request struct {
	HTML     string            `json:"html,omitempty"`
	Markdown string            `json:"markdown,omitempty"`
	BaseURL  string            `json:"base_url,omitempty"`
	Assets   map[string][]byte `json:"assets,omitempty"` // 相对路径到文件内容；与 BaseURL 互斥。
	Engine   string            `json:"engine,omitempty"`
	Options  Options           `json:"options,omitempty"`
}

// Result 持有调用方所有的图片字节、物理像素尺寸和实际使用的引擎。
type Result struct {
	Data      []byte        `json:"-"`
	MediaType string        `json:"media_type"`
	Width     int           `json:"width"`
	Height    int           `json:"height"`
	Engine    string        `json:"engine"`
	Duration  time.Duration `json:"duration_ns"`
}

// Document 已完成默认值和输入校验，供后端实现使用。
type Document struct {
	HTML    string
	BaseURL string
	Options Options
}

// Backend 返回整页、viewport 或 Selector 指定的图像；手动裁剪和编码由 Renderer 完成。
// 实现可额外提供 Err() error，供 Renderer.Status 读取运行期间的故障。
type Backend interface {
	// Render 读取文档资源并返回所选页面区域的图像。
	Render(context.Context, Document) (image.Image, error)
	// Close 释放后端拥有的资源。
	Close() error
}

// EngineConfig 配置后端构造函数及任务槽；Concurrency 为零时使用一个槽。
type EngineConfig struct {
	New         func() (Backend, error)
	Concurrency int
}

// Config 登记可用引擎；DefaultEngine 为空时使用 Blitz。
type Config struct {
	DefaultEngine string
	Engines       map[string]EngineConfig
}

// EngineStatus 提供引擎初始化状态及已创建的任务槽数。
type EngineStatus struct {
	State   string `json:"state"`
	Workers int    `json:"workers"`
	Error   string `json:"error,omitempty"`
}

type engine struct {
	config    EngineConfig
	once      sync.Once
	available chan Backend
	backends  []Backend
	err       error
	mu        sync.Mutex
	status    EngineStatus
}

func (e *engine) init() error {
	// 初始化状态和资源只发布一次；失败时关闭已建立的任务槽。
	e.once.Do(func() {
		e.mu.Lock()
		e.status.State = "starting"
		e.mu.Unlock()
		e.available = make(chan Backend, e.config.Concurrency)
		for range e.config.Concurrency {
			backend, err := e.config.New()
			if err != nil {
				e.err = err
				for _, started := range e.backends {
					e.err = errors.Join(e.err, started.Close())
				}
				e.backends = nil
				break
			}
			e.backends = append(e.backends, backend)
			e.available <- backend
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.err != nil {
			e.status.State, e.status.Error = "failed", e.err.Error()
		} else {
			e.status.State, e.status.Workers = "ready", len(e.backends)
		}
	})
	return e.err
}

// Renderer 可被多个 goroutine 共享。Close 等待已进入的任务释放资源。
type Renderer struct {
	defaultEngine string
	engines       map[string]*engine
	mu            sync.Mutex
	closed        bool
	active        sync.WaitGroup
	closeOnce     sync.Once
	closeErr      error
}

// New 创建延迟初始化引擎的 Renderer，由宿主共享并在退出时关闭。
func New(config Config) (*Renderer, error) {
	if config.DefaultEngine == "" {
		config.DefaultEngine = Blitz
	}
	r := &Renderer{defaultEngine: config.DefaultEngine, engines: make(map[string]*engine)}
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
		r.engines[name] = &engine{config: cfg, status: EngineStatus{State: "idle"}}
	}
	if r.engines[config.DefaultEngine] == nil {
		return nil, fmt.Errorf("default engine %q is not registered", config.DefaultEngine)
	}
	return r, nil
}

func (r *Renderer) begin(name string) (*engine, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, name, ErrClosed
	}
	if name == "" {
		name = r.defaultEngine
	}
	e, ok := r.engines[name]
	if !ok {
		return nil, name, &InputError{fmt.Sprintf("unknown engine %q", name)}
	}
	// 登记任务与关闭准入共用同一把锁，Close 开始等待后不会再加入任务。
	r.active.Add(1)
	return e, name, nil
}

// Warmup 提前初始化指定引擎；name 为空时使用配置的默认引擎。
func (r *Renderer) Warmup(name string) error {
	e, _, err := r.begin(name)
	if err != nil {
		return err
	}
	defer r.active.Done()
	return e.init()
}

// Status 返回独立的引擎状态快照，并读取后端可选的 Err 方法反映运行故障。
func (r *Renderer) Status() map[string]EngineStatus {
	states := make(map[string]EngineStatus, len(r.engines))
	for name, e := range r.engines {
		e.mu.Lock()
		status := e.status
		e.mu.Unlock()
		if status.State == "ready" {
			for _, backend := range e.backends {
				if health, ok := backend.(interface{ Err() error }); ok {
					if err := health.Err(); err != nil {
						status.State, status.Error = "failed", err.Error()
						break
					}
				}
			}
		}
		states[name] = status
	}
	return states
}

// Render 排队取得任务槽，完成资源加载、渲染和编码后释放本次资源。
func (r *Renderer) Render(ctx context.Context, request Request) (result Result, returnErr error) {
	// 1. 在任务准入前完成请求校验，保留调用方传入的取消状态。
	started := time.Now()
	doc, err := prepare(request)
	if err != nil {
		return Result{}, err
	}
	e, name, err := r.begin(request.Engine)
	if err != nil {
		return Result{}, err
	}
	defer r.active.Done()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := e.init(); err != nil {
		return Result{}, fmt.Errorf("%s initialization: %w", name, err)
	}
	var backend Backend
	// 2. 排队可取消；取得任务槽后，每条退出路径都会归还它。
	select {
	case backend = <-e.available:
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	defer func() { e.available <- backend }()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	// 3. 资源服务覆盖整个后端调用；后端结束后才释放本次请求的素材。
	if len(request.Assets) != 0 {
		baseURL, closeAssets, err := serveAssets(request.Assets)
		if err != nil {
			return Result{}, err
		}
		defer func() { returnErr = errors.Join(returnErr, closeAssets()) }()
		doc.BaseURL = baseURL
	}
	img, err := backend.Render(ctx, doc)
	if err != nil {
		return Result{}, errors.Join(ctx.Err(), fmt.Errorf("%s render: %w", name, err))
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	// 4. 统一裁剪和编码，让本地与远程调用获得相同的结果含义。
	result, err = encode(img, doc.Options)
	if err != nil {
		return Result{}, err
	}
	result.Engine, result.Duration = name, time.Since(started)
	return result, nil
}

// Close 等待已进入的任务结束，关闭所有已初始化的后端。
func (r *Renderer) Close() error {
	r.closeOnce.Do(func() {
		r.mu.Lock()
		r.closed = true
		r.mu.Unlock()
		r.active.Wait()
		for _, e := range r.engines {
			for _, backend := range e.backends {
				r.closeErr = errors.Join(r.closeErr, backend.Close())
			}
		}
	})
	return r.closeErr
}

func prepare(request Request) (Document, error) {
	fail := func(message string) (Document, error) { return Document{}, &InputError{message} }
	if (request.HTML == "") == (request.Markdown == "") {
		return fail("provide exactly one of html or markdown")
	}
	if len(request.Assets) != 0 && request.BaseURL != "" {
		return fail("choose assets or base_url")
	}
	if err := validateAssets(request.Assets); err != nil {
		return Document{}, err
	}
	opts := request.Options
	if opts.Selector != "" && opts.Clip != nil {
		return fail("choose selector or clip")
	}
	if opts.Width == 0 {
		opts.Width = 800
	}
	if opts.Height == 0 {
		opts.Height = 720
	}
	if opts.DPR == 0 {
		opts.DPR = 1
	}
	if opts.Format == "" {
		opts.Format = "png"
	}
	if opts.Quality == 0 {
		opts.Quality = 90
	}
	if opts.ResourceTimeoutMS == 0 {
		opts.ResourceTimeoutMS = 10000
	}
	if opts.Width < 1 || opts.Height < 1 {
		return fail("viewport dimensions must be positive")
	}
	if !finite(opts.DPR) || opts.DPR <= 0 {
		return fail("device_scale_factor must be finite and positive")
	}
	if opts.Format != "png" && opts.Format != "jpeg" {
		return fail("type must be png or jpeg")
	}
	if opts.Quality < 1 || opts.Quality > 100 {
		return fail("quality must be between 1 and 100")
	}
	if opts.ResourceTimeoutMS < 1 || uint64(opts.ResourceTimeoutMS) > math.MaxUint32 {
		return fail("resource_timeout_ms must fit a positive uint32")
	}
	if clip := opts.Clip; clip != nil {
		if !finite(clip.X) || !finite(clip.Y) || !finite(clip.Width) || !finite(clip.Height) || clip.X < 0 || clip.Y < 0 || clip.Width <= 0 || clip.Height <= 0 {
			return fail("clip requires nonnegative x/y and positive finite width/height")
		}
	}
	markup := request.HTML
	if request.Markdown != "" {
		var err error
		markup, err = MarkdownHTML(request.Markdown)
		if err != nil {
			return Document{}, err
		}
	}
	if strings.ContainsRune(markup, 0) || strings.ContainsRune(request.BaseURL, 0) || strings.ContainsRune(opts.Selector, 0) {
		return fail("html, base_url and selector must not contain NUL bytes")
	}
	return Document{HTML: markup, BaseURL: request.BaseURL, Options: opts}, nil
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func encode(img image.Image, opts Options) (Result, error) {
	if clip := opts.Clip; clip != nil {
		values := []float64{clip.X * opts.DPR, clip.Y * opts.DPR, (clip.X + clip.Width) * opts.DPR, (clip.Y + clip.Height) * opts.DPR}
		for _, value := range values {
			if !finite(value) || value >= float64(math.MaxInt) {
				return Result{}, &InputError{"clip exceeds pixel coordinate range"}
			}
		}
		bounds := image.Rect(int(math.Round(values[0])), int(math.Round(values[1])), int(math.Round(values[2])), int(math.Round(values[3])))
		if bounds.Empty() || !bounds.In(img.Bounds()) {
			return Result{}, &InputError{fmt.Sprintf("clip %v is outside rendered image %v", bounds, img.Bounds())}
		}
		cropped := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		draw.Draw(cropped, cropped.Bounds(), img, bounds.Min, draw.Src)
		img = cropped
	}
	var data bytes.Buffer
	media := "image/png"
	var err error
	if opts.Format == "jpeg" {
		flat := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		draw.Draw(flat, flat.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.Draw(flat, flat.Bounds(), img, img.Bounds().Min, draw.Over)
		err = jpeg.Encode(&data, flat, &jpeg.Options{Quality: opts.Quality})
		media = "image/jpeg"
	} else {
		err = png.Encode(&data, img)
	}
	if err != nil {
		return Result{}, fmt.Errorf("encode %s: %w", opts.Format, err)
	}
	return Result{Data: data.Bytes(), MediaType: media, Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}, nil
}
