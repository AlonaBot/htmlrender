// Package chromium 通过 CDP 管理共享浏览器及每次渲染的独立上下文。
package chromium

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/AlonaBot/htmlrender"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// Engine 持有共享浏览器；每次 Render 创建独立页面上下文。
type Engine struct {
	mutex           sync.Mutex // 保护共享浏览器的替换、状态读取与关闭。
	executable      string
	closed          bool
	context         context.Context
	cancel          context.CancelFunc
	allocatorCancel context.CancelFunc
	closeOnce       sync.Once
	closeError      error
}

// New 返回登记到 [htmlrender.EngineConfig] 的构造函数。首次调用启动浏览器，
// 同一构造函数创建的并发实例共享该浏览器，每个任务仍使用独立页面；
// executable 为空时由 chromedp 查找浏览器程序。
func New(executable string) func() (htmlrender.Engine, error) {
	var once sync.Once
	var engine *Engine
	var err error
	return func() (htmlrender.Engine, error) {
		once.Do(func() {
			engine = &Engine{executable: executable}
			if err = engine.start(); err != nil {
				engine = nil
			}
		})
		if err != nil {
			return nil, err
		}
		return engine, nil
	}
}

func (b *Engine) start() error {
	options := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	if b.executable != "" {
		options = append(options, chromedp.ExecPath(b.executable))
	}
	allocator, allocatorCancel := chromedp.NewExecAllocator(context.Background(), options...)
	root, cancel := chromedp.NewContext(allocator)
	if err := chromedp.Do(root); err != nil {
		cancel()
		allocatorCancel()
		return err
	}
	b.context, b.cancel, b.allocatorCancel = root, cancel, allocatorCancel
	return nil
}

func (b *Engine) browserError() error {
	if err := b.context.Err(); err != nil {
		return fmt.Errorf("browser stopped: %w", err)
	}
	select {
	case <-chromedp.FromContext(b.context).Browser.LostConnection:
		return errors.New("browser connection lost")
	default:
		return nil
	}
}

// Err 返回共享浏览器当前的退出或连接错误，供运行状态检查使用。
func (b *Engine) Err() error {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.closed {
		return htmlrender.ErrClosed
	}
	return b.browserError()
}

func (b *Engine) browserContext() (context.Context, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.closed {
		return nil, htmlrender.ErrClosed
	}
	if b.browserError() != nil {
		// 只为新请求重建已退出的浏览器；失败中的页面保留原始错误，避免重复执行脚本。
		b.cancel()
		b.allocatorCancel()
		if err := b.start(); err != nil {
			return nil, err
		}
	}
	return b.context, nil
}

// chromedp 用百分数表示整页截图质量；Renderer 负责最终图片编码。
const maximumScreenshotQuality = 100

var headTag = regexp.MustCompile(`(?i)<head(?:\s[^>]*)?>`)

// cdproto 的 RGBA.A 使用 omitzero；这里保留显式 alpha=0，避免协议默认变成 1。
type backgroundParams struct {
	Color backgroundColor `json:"color"`
}
type backgroundColor struct {
	Red   int     `json:"r"`
	Green int     `json:"g"`
	Blue  int     `json:"b"`
	Alpha float64 `json:"a"`
}

func withBase(markup, base string) string {
	if base == "" {
		return markup
	}
	tag := `<base href="` + html.EscapeString(base) + `">`
	if location := headTag.FindStringIndex(markup); location != nil {
		return markup[:location[1]] + tag + markup[location[1]:]
	}
	return "<!doctype html><head>" + tag + "</head>" + markup
}

// Render 等待页面、字体与图片就绪，返回整页、viewport 或指定元素的截图。
// 浏览器已退出时为本次新请求重建；执行中的请求失败后保留错误，不重复执行页面。
func (b *Engine) Render(ctx context.Context, content htmlrender.Page) (image.Image, error) {
	return b.render(ctx, content, false)
}

// RenderRestricted 在导航前禁用脚本，只向页面提供主文档和内联图片、字体。
func (b *Engine) RenderRestricted(ctx context.Context, content htmlrender.Page) (image.Image, error) {
	if content.BaseURL != "" {
		return nil, &htmlrender.InputError{Cause: errors.New("restricted rendering forbids base_url")}
	}
	return b.render(ctx, content, true)
}

const restrictedPolicy = "sandbox; default-src 'none'; base-uri 'none'; form-action 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:"

func (b *Engine) render(ctx context.Context, content htmlrender.Page, restricted bool) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	browser, err := b.browserContext()
	if err != nil {
		return nil, err
	}

	// 1. 建立与 BaseURL 一致的页面来源，保留资源的相对引用含义。
	documentURL := url.URL{Scheme: "http", Host: "127.0.0.1", Path: "/__htmlrender__/" + rand.Text() + ".html"}
	fileSource := false
	navigationURL := documentURL.String()
	if content.BaseURL != "" {
		base, err := url.Parse(content.BaseURL)
		if err != nil {
			return nil, err
		}
		// file 资源需要 file 页面来源；about:blank 的不透明来源会拦截它们。
		switch base.Scheme {
		case "file":
			navigationURL = base.String()
			fileSource = true
		case "http", "https":
			documentURL.Scheme, documentURL.Host = base.Scheme, base.Host
			navigationURL = documentURL.String()
		}
	}

	// 2. 独立页面持有本次加载事件，取消只关闭当前请求的上下文。
	var options []chromedp.CreateBrowserContextOption
	headers := []*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html; charset=utf-8"}}
	if restricted {
		// 预连接可能绕过 Fetch 事件；独立上下文使用不可连接的代理，并取消回环直连。
		options = append(options, func(params *target.CreateBrowserContextParams) {
			params.ProxyServer = "http://127.0.0.1:0"
			params.ProxyBypassList = "<-loopback>"
		})
		headers = append(headers, &fetch.HeaderEntry{Name: "Content-Security-Policy", Value: restrictedPolicy},
			&fetch.HeaderEntry{Name: "X-DNS-Prefetch-Control", Value: "off"})
	}
	tab, cancel := chromedp.NewContext(browser, chromedp.WithNewBrowserContext(options...))
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	loading, endLoading := context.WithTimeout(tab, content.Options.ResourceTimeout)
	defer endLoading()
	var mutex sync.Mutex
	var failures []string
	resourceError := func() error {
		mutex.Lock()
		defer mutex.Unlock()
		if len(failures) == 0 {
			return nil
		}
		return errors.New(strings.Join(failures, "\n"))
	}
	requests := make(map[network.RequestID]string)
	resourceTypes := make(map[network.RequestID]network.ResourceType)
	pendingStatuses := make(map[network.RequestID]int64)
	documentSent := false
	if err := chromedp.Listen(loading, func(event any) {
		mutex.Lock()
		defer mutex.Unlock()
		switch event := event.(type) {
		case *fetch.EventRequestPaused:
			provide := !restricted || (!documentSent && event.ResourceType == network.ResourceTypeDocument && event.Request.URL == navigationURL)
			if provide {
				documentSent = true
			}

			// CDP 事件回调运行在消息循环内；命令必须由另一个 goroutine 发出。
			go func() {
				tabTarget := chromedp.FromContext(loading).Target
				var err error
				action := "provide HTML document: "
				if provide {
					_, err = cdp.Call(loading, tabTarget, fetch.FulfillRequest, fetch.FulfillRequestParams{RequestID: event.RequestID, ResponseCode: http.StatusOK, ResponseHeaders: headers, Body: []byte(withBase(content.HTML, content.BaseURL))})
				} else {
					action = "block resource request: "
					_, err = cdp.Call(loading, tabTarget, fetch.FailRequest, fetch.FailRequestParams{RequestID: event.RequestID, ErrorReason: network.ErrorReasonBlockedByClient})
				}
				if err != nil {
					mutex.Lock()
					failures = append(failures, action+err.Error())
					mutex.Unlock()
				}
			}()
		case *network.EventRequestWillBeSent:
			requests[event.RequestID] = event.Request.URL
			resourceTypes[event.RequestID] = event.Type

			// 重定向会复用 RequestID，已匹配的状态只处理一次。
			if status, ok := pendingStatuses[event.RequestID]; ok && event.Type != "" {
				delete(pendingStatuses, event.RequestID)
				if event.Type != network.ResourceTypeOther {
					failures = append(failures, fmt.Sprintf("HTTP %d for %s", status, event.Request.URL))
				}
			}
		case *network.EventLoadingFailed:
			// 子框架被 CSP 拒绝时没有 BlockedReason，只能按错误文本识别。
			if restricted && (event.BlockedReason == network.BlockedReasonCsp || event.ErrorText == "net::ERR_BLOCKED_BY_CSP" || event.ErrorText == "net::ERR_BLOCKED_BY_CLIENT") {
				return
			}

			// 标签页图标等 Other 资源只影响浏览器界面，截图的依赖由具体类型记录。
			if event.Type == network.ResourceTypeOther {
				return
			}
			detail := event.ErrorText
			if event.BlockedReason != "" {
				detail += "; blocked: " + string(event.BlockedReason)
			}
			if event.CorsErrorStatus != nil {
				detail += fmt.Sprintf("; CORS: %+v", event.CorsErrorStatus)
			}
			failures = append(failures, fmt.Sprintf("%s: %s", requests[event.RequestID], detail))
		case *network.EventResponseReceived:
			if event.Type == network.ResourceTypeOther {
				return
			}
			if event.Response.Status >= http.StatusBadRequest {
				failures = append(failures, fmt.Sprintf("HTTP %d for %s", event.Response.Status, event.Response.URL))
			}
		case *network.EventResponseReceivedExtraInfo:
			// CORS 失败可能只有 ExtraInfo 提供状态码，且它可能先于请求事件到达。
			if event.StatusCode < http.StatusBadRequest {
				return
			}
			switch resourceTypes[event.RequestID] {
			case "":
				pendingStatuses[event.RequestID] = event.StatusCode
			case network.ResourceTypeOther:
				return
			default:
				failures = append(failures, fmt.Sprintf("HTTP %d for %s", event.StatusCode, requests[event.RequestID]))
			}
		case *runtime.EventExceptionThrown:
			detail := event.ExceptionDetails.Text
			if event.ExceptionDetails.Exception != nil {
				detail += ": " + event.ExceptionDetails.Exception.Description
			}
			failures = append(failures, "JavaScript: "+detail)
		}
	}); err != nil {
		return nil, err
	}
	if err := chromedp.Do(loading,
		chromedp.EmulateViewport(int64(content.Options.ViewportWidth), int64(content.Options.ViewportHeight), chromedp.EmulateScale(content.Options.DeviceScaleFactor)),
		chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
			_, err := cdp.Call(ctx, target, network.Enable, network.EnableParams{})
			if err != nil {
				return err
			}
			if restricted {
				if _, err := cdp.Call(ctx, target, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true}); err != nil {
					return err
				}

				// 省略过滤条件，主文档之外的请求一律拒绝。
				if _, err := cdp.Call(ctx, target, fetch.Enable, fetch.EnableParams{}); err != nil {
					return err
				}
			} else if !fileSource {
				// 拦截唯一的主文档地址；子资源由浏览器正常加载。
				_, err = cdp.Call(ctx, target, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: navigationURL, ResourceType: network.ResourceTypeDocument}}})
				if err != nil {
					return err
				}
			}
			if content.Options.Transparent {
				command := cdp.Command[backgroundParams, cdp.Empty]{Method: emulation.CommandSetDefaultBackgroundColorOverride}
				_, err = cdp.Call(ctx, target, command, backgroundParams{})
			}
			return err
		}),
	); err != nil {
		return nil, err
	}
	err = chromedp.Do(loading, chromedp.Navigate(navigationURL))
	if err != nil {
		return nil, errors.Join(err, resourceError())
	}
	if fileSource {
		_, err = chromedp.Run(loading, chromedp.WaitEvent(page.LoadEventFired, nil,
			chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
				tree, err := cdp.Call(ctx, target, page.GetFrameTree, cdp.Empty{})
				if err != nil {
					return err
				}
				_, err = cdp.Call(ctx, target, page.SetDocumentContent, page.SetDocumentContentParams{FrameID: tree.FrameTree.Frame.ID, HTML: withBase(content.HTML, content.BaseURL)})
				return err
			})))
		if err != nil {
			return nil, errors.Join(err, resourceError())
		}
	}
	if content.Options.Selector != "" {
		if _, err := chromedp.Run(loading, chromedp.WaitReady(chromedp.CSS(content.Options.Selector))); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, &htmlrender.InputError{Cause: fmt.Errorf("selector %q: %w", content.Options.Selector, err)}
		}
	}

	// 受限页面以导航的 load 事件为准，禁用脚本后无法等待动画帧。
	if !restricted {
		_, err = chromedp.Run(loading, chromedp.Evaluate[bool](`(async () => {
 await document.fonts.ready;
 await Promise.all(Array.from(document.images, image => image.decode().catch(error => {
   throw new Error('image decode failed: ' + image.currentSrc + ': ' + error.message);
 })));
 await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
 return true;
})()`, chromedp.EvalAwaitPromise))
		if err != nil {
			return nil, errors.Join(err, resourceError())
		}
	}
	if err := resourceError(); err != nil {
		return nil, err
	}

	// 3. 资源就绪后按请求区域截图，由共享渲染层统一编码输出。
	var data []byte
	if content.Options.Selector != "" {
		selector, err := json.Marshal(content.Options.Selector)
		if err != nil {
			return nil, err
		}
		bounds, err := chromedp.Run(loading, chromedp.Evaluate[htmlrender.Rect](`(() => {
 const rect = document.querySelector(`+string(selector)+`).getBoundingClientRect();
 return {x: rect.x + scrollX, y: rect.y + scrollY, width: rect.width, height: rect.height};
})()`))
		if err != nil {
			return nil, err
		}
		dpr := content.Options.DeviceScaleFactor
		x, y := math.Round(bounds.X*dpr), math.Round(bounds.Y*dpr)
		width := math.Round((bounds.X+bounds.Width)*dpr) - x
		height := math.Round((bounds.Y+bounds.Height)*dpr) - y
		if bounds.X < 0 || bounds.Y < 0 || width <= 0 || height <= 0 {
			return nil, &htmlrender.InputError{Cause: fmt.Errorf("selector %q has no screenshot area in the document", content.Options.Selector)}
		}
		data, err = chromedp.Run(tab, chromedp.Action[[]byte](func(ctx context.Context, target *chromedp.Target) ([]byte, error) {
			capture, err := cdp.Call(ctx, target, page.CaptureScreenshot, page.CaptureScreenshotParams{
				Clip:                  &page.Viewport{X: x / dpr, Y: y / dpr, Width: width / dpr, Height: height / dpr, Scale: 1},
				CaptureBeyondViewport: new(true), FromSurface: new(true), Format: page.CaptureScreenshotFormatPng,
			})
			if err != nil {
				return nil, err
			}
			return capture.Data, nil
		}))
		if err != nil {
			return nil, err
		}
	} else if !content.Options.ViewportOnly {
		data, err = chromedp.Run(tab, chromedp.FullScreenshot(maximumScreenshotQuality))
	} else {
		data, err = chromedp.Run(tab, chromedp.CaptureScreenshot())
	}
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(data))
}

// Close 关闭共享浏览器，并保留第一次关闭的结果。
func (b *Engine) Close() error {
	b.closeOnce.Do(func() {
		b.mutex.Lock()
		defer b.mutex.Unlock()
		b.closed = true
		b.closeError = chromedp.Cancel(b.context)
		b.cancel()
		b.allocatorCancel()
	})
	return b.closeError
}
