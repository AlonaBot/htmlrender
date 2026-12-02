// Package blitz 通过本仓的 HTML/RGBA 桥接提供 CPU 渲染引擎。
package blitz

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/AlonaBot/htmlrender"
	"github.com/AlonaBot/htmlrender/internal/blitznative"
)

// Engine 持有一个由当前引擎实例独占使用的原生 Context。
type Engine struct{ native *blitznative.Context }

// CPU 渲染器按 uint16 计数并向上对齐瓦片，物理高度上限见原生桥接 MAX_RENDER_HEIGHT。
const maximumRenderHeight = 65_532

// New 返回登记到 [htmlrender.EngineConfig] 的构造函数；每次调用创建独立原生 Context，
// 由 Renderer 在使用结束后关闭。
func New() func() (htmlrender.Engine, error) {
	return func() (htmlrender.Engine, error) {
		ctx, err := blitznative.New(0)
		if err != nil {
			return nil, err
		}
		return &Engine{native: ctx}, nil
	}
}

// Render 读取页面资源并渲染图像；进入原生调用后在返回时报告取消。
func (e *Engine) Render(ctx context.Context, page htmlrender.Page) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	opts := blitznative.DefaultOptions()
	if uint64(page.Options.ViewportWidth) > math.MaxUint32 || uint64(page.Options.ViewportHeight) > math.MaxUint32 {
		return nil, &htmlrender.InputError{Cause: errors.New("blitz viewport dimensions exceed uint32")}
	}
	opts.Width, opts.Height = uint32(page.Options.ViewportWidth), uint32(page.Options.ViewportHeight)
	opts.Scale = float32(page.Options.DeviceScaleFactor)
	// 使用引擎实际像素上限，避免沿用桥接默认 4000 CSS px 的长图上限。
	maxHeight := math.Floor(maximumRenderHeight / float64(opts.Scale))
	if maxHeight < 1 || maxHeight > math.MaxUint32 {
		return nil, &htmlrender.InputError{Cause: errors.New("blitz scale is outside supported dimension range")}
	}
	opts.MaxHeight = uint32(maxHeight)
	opts.FitContentHeight = !page.Options.ViewportOnly
	opts.Selector = page.Options.Selector
	opts.NetworkTimeoutMilliseconds = uint32(page.Options.ResourceTimeout.Milliseconds())
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline).Milliseconds()
		if remaining < 1 {
			return nil, context.DeadlineExceeded
		}
		if remaining < int64(opts.NetworkTimeoutMilliseconds) {
			opts.NetworkTimeoutMilliseconds = uint32(remaining)
		}
	}
	if page.Options.Transparent {
		opts.BackgroundRGBA = 0
	}
	img, err := e.native.RenderHTML(page.HTML, page.BaseURL, opts)
	if err != nil {
		var nativeError *blitznative.Error
		if errors.As(err, &nativeError) && nativeError.Code == blitznative.InvalidArgument {
			return nil, &htmlrender.InputError{Cause: err}
		}
		return nil, fmt.Errorf("native: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return img, nil
}

// Close 释放当前引擎实例持有的原生 Context。
func (e *Engine) Close() error {
	e.native.Close()
	return nil
}
