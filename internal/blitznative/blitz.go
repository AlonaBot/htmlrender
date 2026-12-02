// Package blitznative 绑定 Blitz C ABI，管理原生 Context、RGBA 内存和线程本地错误。
//
// [Context] 将原生图像复制到 Go 内存。绑定精简自 xo/blitz v0.5.0，许可见同目录 LICENSE。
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

// InvalidArgument 对应原生桥接的输入错误状态码。
const InvalidArgument = int(C.BLITZ_ERR_INVALID_ARG)

// Error 保留原生调用名称、状态码与线程本地错误消息。
type Error struct {
	Operation string
	Code      int
	Message   string
}

// Error 返回包含原生状态码的完整调用错误。
func (e *Error) Error() string {
	return fmt.Sprintf("blitz: %s: %s (code %d)", e.Operation, e.Message, e.Code)
}

// Options 映射 C ABI 渲染参数，尺寸以 CSS 像素表示，Scale 为像素缩放。
type Options struct {
	Width, Height              uint32
	Scale                      float32
	MaxHeight                  uint32
	BackgroundRGBA             uint32
	NetworkTimeoutMilliseconds uint32 // 子资源获取期限，单位为毫秒。
	FitContentHeight           bool
	Selector                   string
}

// DefaultOptions 读取当前 C ABI 定义的默认渲染参数。
func DefaultOptions() Options {
	d := C.blitz_render_options_default()
	return Options{Width: uint32(d.width), Height: uint32(d.height), Scale: float32(d.scale), MaxHeight: uint32(d.max_height), BackgroundRGBA: uint32(d.background_rgba), NetworkTimeoutMilliseconds: uint32(d.net_timeout_ms), FitContentHeight: d.fit_content_height != 0}
}

// Context 拥有原生指针，锁保证渲染结束前不会被 Close 释放。
type Context struct {
	mutex   sync.RWMutex
	pointer *C.BlitzContext
}

// New 创建原生 Context；workerThreads 为零时使用桥接的默认线程设置。
func New(workerThreads uint32) (*Context, error) {
	// Context 创建与读取线程本地错误在同一个 OS 线程完成。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pointer := C.blitz_context_new(C.uint32_t(workerThreads))
	if pointer == nil {
		return nil, lastError("context_new", InvalidArgument)
	}
	c := &Context{pointer: pointer}
	runtime.SetFinalizer(c, (*Context).Close)
	return c, nil
}

// Close 释放原生 Context，重复调用保持已关闭状态。
func (c *Context) Close() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.pointer == nil {
		return
	}
	C.blitz_context_free(c.pointer)
	c.pointer = nil
	runtime.SetFinalizer(c, nil)
}

// RenderHTML 渲染 HTML，将原生 RGBA 复制到 Go 内存后释放原生图像。
func (c *Context) RenderHTML(markup, baseURL string, opts Options) (*image.RGBA, error) {
	// 错误位于 Rust 的线程本地槽；原生调用和读取错误必须在同一 OS 线程。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	if c.pointer == nil {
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
	options.net_timeout_ms = C.uint32_t(opts.NetworkTimeoutMilliseconds)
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
	code := C.blitz_render_html(c.pointer, source, base, &options, &rendered)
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

func lastError(operation string, code int) error {
	return &Error{Operation: operation, Code: code, Message: C.GoString(C.blitz_last_error_message())}
}
