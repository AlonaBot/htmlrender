// Package blitznative 是 xo/blitz v0.5.0 C ABI 绑定的精简版本。
// 上游 MIT 许可证见同目录 LICENSE。这里只保留 SDK 实际使用的 HTML 渲染路径。
package blitznative

/*
#cgo CFLAGS: -I${SRCDIR}/../../native/blitz-c/include
#cgo darwin LDFLAGS: -framework Security -framework CoreFoundation -framework CoreText -framework CoreGraphics -framework Foundation -lobjc -liconv -lresolv
#cgo linux LDFLAGS: -ldl -lpthread -lm -lfontconfig
#include <stdlib.h>
#include "blitz.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"unsafe"
)

// ErrClosed 表示原生 Context 已释放。
var ErrClosed = errors.New("blitz: context is closed")

// Error 保留原生调用名称、状态码与线程本地错误消息。
type Error struct {
	Op      string
	Code    int
	Message string
}

// Error 返回包含原生状态码的完整调用错误。
func (e *Error) Error() string {
	return fmt.Sprintf("blitz: %s: %s (code %d)", e.Op, e.Message, e.Code)
}

// Options 映射 C ABI 渲染参数，尺寸以 CSS 像素表示，Scale 为像素缩放。
type Options struct {
	Width, Height    uint32
	Scale            float32
	MaxHeight        uint32
	BackgroundRGBA   uint32
	NetTimeoutMillis uint32 // 子资源获取期限，单位为毫秒。
	FitContentHeight bool
	Selector         string
}

// DefaultOptions 读取当前 C ABI 定义的默认渲染参数。
func DefaultOptions() Options {
	d := C.blitz_render_options_default()
	return Options{Width: uint32(d.width), Height: uint32(d.height), Scale: float32(d.scale), MaxHeight: uint32(d.max_height), BackgroundRGBA: uint32(d.background_rgba), NetTimeoutMillis: uint32(d.net_timeout_ms), FitContentHeight: d.fit_content_height != 0}
}

// Context 拥有原生指针，锁保证渲染结束前不会被 Close 释放。
type Context struct {
	mu  sync.RWMutex
	ptr *C.BlitzContext
}

// New 创建原生 Context；workerThreads 为零时使用桥接的默认线程设置。
func New(workerThreads uint32) (*Context, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ptr := C.blitz_context_new(C.uint32_t(workerThreads))
	if ptr == nil {
		return nil, lastError("context_new", -1)
	}
	c := &Context{ptr: ptr}
	runtime.SetFinalizer(c, func(c *Context) { c.Close() })
	return c, nil
}

// Close 释放原生 Context，重复关闭保留成功结果。
func (c *Context) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ptr == nil {
		return nil
	}
	C.blitz_context_free(c.ptr)
	c.ptr = nil
	runtime.SetFinalizer(c, nil)
	return nil
}

// RenderHTML 渲染 HTML，将原生 RGBA 复制到 Go 内存后释放原生图像。
func (c *Context) RenderHTML(markup, baseURL string, opts Options) (*image.RGBA, error) {
	// 错误位于 Rust 的线程本地槽；原生调用和读取错误必须在同一 OS 线程。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.ptr == nil {
		return nil, ErrClosed
	}
	defer runtime.KeepAlive(c)
	source := C.CString(markup)
	defer C.free(unsafe.Pointer(source))
	var base *C.char
	if baseURL != "" {
		base = C.CString(baseURL)
		defer C.free(unsafe.Pointer(base))
	}
	options := C.blitz_render_options_default()
	options.width = C.uint32_t(opts.Width)
	options.height = C.uint32_t(opts.Height)
	options.scale = C.float(opts.Scale)
	options.max_height = C.uint32_t(opts.MaxHeight)
	options.background_rgba = C.uint32_t(opts.BackgroundRGBA)
	options.net_timeout_ms = C.uint32_t(opts.NetTimeoutMillis)
	options.fit_content_height = 0
	if opts.Selector != "" {
		selector := C.CString(opts.Selector)
		defer C.free(unsafe.Pointer(selector))
		options.selector = selector
	}
	if opts.FitContentHeight {
		options.fit_content_height = 1
	}
	var rendered C.BlitzImage
	code := C.blitz_render_html(c.ptr, source, base, &options, &rendered)
	if code != C.BLITZ_OK {
		return nil, lastError("render_html", int(code))
	}
	defer C.blitz_image_free(&rendered)
	// 复制到 Go 所有的内存，返回值可在 Context 关闭后继续使用。
	pixels := unsafe.Slice((*byte)(unsafe.Pointer(rendered.data)), int(rendered.len))
	output := &image.RGBA{Pix: make([]byte, len(pixels)), Stride: int(rendered.stride), Rect: image.Rect(0, 0, int(rendered.width), int(rendered.height))}
	copy(output.Pix, pixels)
	return output, nil
}

func lastError(op string, code int) error {
	return &Error{Op: op, Code: code, Message: C.GoString(C.blitz_last_error_message())}
}
