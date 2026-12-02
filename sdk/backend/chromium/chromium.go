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
	"time"

	"github.com/AlonaBot/htmlrender/sdk/htmlrender"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// Backend 持有共享浏览器；每次 Render 创建独立页面上下文。
type Backend struct {
	mutex           sync.Mutex // 保护共享浏览器的替换、状态读取与关闭。
	executable      string
	closed          bool
	context         context.Context
	cancel          context.CancelFunc
	allocatorCancel context.CancelFunc
	closeOnce       sync.Once
	closeError      error
}

// Factory 使多个并行任务槽共享同一个 browser；每个任务仍使用独立页面。
func Factory(executable string) func() (htmlrender.Backend, error) {
	var once sync.Once
	var backend htmlrender.Backend
	var err error
	return func() (htmlrender.Backend, error) {
		once.Do(func() { backend, err = New(executable) })
		return backend, err
	}
}

// New 启动浏览器；executable 为空时由 chromedp 查找浏览器程序。
func New(executable string) (htmlrender.Backend, error) {
	b := &Backend{executable: executable}
	if err := b.start(); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *Backend) start() error {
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

func (b *Backend) browserError() error {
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
func (b *Backend) Err() error {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.closed {
		return htmlrender.ErrClosed
	}
	return b.browserError()
}

func (b *Backend) browserContext() (context.Context, error) {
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
func (b *Backend) Render(ctx context.Context, doc htmlrender.Document) (image.Image, error) {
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
	if doc.BaseURL != "" {
		base, err := url.Parse(doc.BaseURL)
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
	tab, cancel := chromedp.NewContext(browser, chromedp.WithNewBrowserContext())
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	loading, endLoading := context.WithTimeout(tab, time.Duration(doc.Options.ResourceTimeoutMilliseconds)*time.Millisecond)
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
	if err := chromedp.Listen(loading, func(event any) {
		mutex.Lock()
		defer mutex.Unlock()
		switch event := event.(type) {
		case *fetch.EventRequestPaused:
			// CDP 事件回调运行在消息循环内；命令必须由另一个 goroutine 发出。
			go func() {
				_, err := cdp.Call(loading, chromedp.FromContext(loading).Target, fetch.FulfillRequest, fetch.FulfillRequestParams{RequestID: event.RequestID, ResponseCode: http.StatusOK, ResponseHeaders: []*fetch.HeaderEntry{{Name: "Content-Type", Value: "text/html; charset=utf-8"}}, Body: []byte(withBase(doc.HTML, doc.BaseURL))})
				if err != nil {
					mutex.Lock()
					failures = append(failures, "provide HTML document: "+err.Error())
					mutex.Unlock()
				}
			}()
		case *network.EventRequestWillBeSent:
			requests[event.RequestID] = event.Request.URL
			resourceTypes[event.RequestID] = event.Type
		case *network.EventLoadingFailed:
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
			if resourceTypes[event.RequestID] == network.ResourceTypeOther {
				return
			}
			if event.StatusCode >= http.StatusBadRequest {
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
		chromedp.EmulateViewport(int64(doc.Options.Width), int64(doc.Options.Height), chromedp.EmulateScale(doc.Options.DeviceScaleFactor)),
		chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
			_, err := cdp.Call(ctx, target, network.Enable, network.EnableParams{})
			if err != nil {
				return err
			}
			if !fileSource {
				// 拦截唯一的主文档地址；子资源由浏览器正常加载。
				_, err = cdp.Call(ctx, target, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: navigationURL, ResourceType: network.ResourceTypeDocument}}})
				if err != nil {
					return err
				}
			}
			if doc.Options.OmitBackground {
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
				_, err = cdp.Call(ctx, target, page.SetDocumentContent, page.SetDocumentContentParams{FrameID: tree.FrameTree.Frame.ID, HTML: withBase(doc.HTML, doc.BaseURL)})
				return err
			})))
		if err != nil {
			return nil, errors.Join(err, resourceError())
		}
	}
	if doc.Options.Selector != "" {
		if _, err := chromedp.Run(loading, chromedp.WaitReady(chromedp.CSS(doc.Options.Selector))); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, &htmlrender.InputError{Cause: fmt.Errorf("selector %q: %w", doc.Options.Selector, err)}
		}
	}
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
	if err := resourceError(); err != nil {
		return nil, err
	}
	// 3. 资源就绪后按请求区域截图，由共享渲染层统一编码输出。
	var data []byte
	if doc.Options.Selector != "" {
		selector, err := json.Marshal(doc.Options.Selector)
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
		dpr := doc.Options.DeviceScaleFactor
		x, y := math.Round(bounds.X*dpr), math.Round(bounds.Y*dpr)
		width := math.Round((bounds.X+bounds.Width)*dpr) - x
		height := math.Round((bounds.Y+bounds.Height)*dpr) - y
		if bounds.X < 0 || bounds.Y < 0 || width <= 0 || height <= 0 {
			return nil, &htmlrender.InputError{Cause: fmt.Errorf("selector %q has no screenshot area in the document", doc.Options.Selector)}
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
	} else if doc.Options.FullPage == nil || *doc.Options.FullPage {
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
func (b *Backend) Close() error {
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
