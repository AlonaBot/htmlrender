// Package blitz 通过本仓的 HTML/RGBA 桥接提供 CPU 渲染后端。
package blitz

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/AlonaBot/htmlrender/internal/blitznative"
	"github.com/AlonaBot/htmlrender/sdk/htmlrender"
)

// Backend 持有一个由当前任务槽独占使用的原生 Context。
type Backend struct{ native *blitznative.Context }

// CPU 渲染器按 uint16 计数并向上对齐瓦片，物理高度上限见原生桥接 MAX_RENDER_HEIGHT。
const maximumRenderHeight = 65_532

// New 创建后端，由 Renderer 在使用结束后关闭。
func New() (htmlrender.Backend, error) {
	ctx, err := blitznative.New(0)
	if err != nil {
		return nil, err
	}
	return &Backend{native: ctx}, nil
}

// Render 读取文档资源并渲染图像；进入原生调用后在返回时报告取消。
func (b *Backend) Render(ctx context.Context, doc htmlrender.Document) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	opts := blitznative.DefaultOptions()
	if uint64(doc.Options.Width) > math.MaxUint32 || uint64(doc.Options.Height) > math.MaxUint32 {
		return nil, &htmlrender.InputError{Cause: errors.New("blitz viewport dimensions exceed uint32")}
	}
	opts.Width, opts.Height = uint32(doc.Options.Width), uint32(doc.Options.Height)
	opts.Scale = float32(doc.Options.DeviceScaleFactor)
	// 使用引擎实际像素上限，避免沿用桥接默认 4000 CSS px 的长图上限。
	maxHeight := math.Floor(maximumRenderHeight / float64(opts.Scale))
	if maxHeight < 1 || maxHeight > math.MaxUint32 {
		return nil, &htmlrender.InputError{Cause: errors.New("blitz scale is outside supported dimension range")}
	}
	opts.MaxHeight = uint32(maxHeight)
	opts.FitContentHeight = doc.Options.FullPage == nil || *doc.Options.FullPage
	opts.Selector = doc.Options.Selector
	opts.NetworkTimeoutMilliseconds = uint32(doc.Options.ResourceTimeoutMilliseconds)
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline).Milliseconds()
		if remaining < 1 {
			return nil, context.DeadlineExceeded
		}
		if remaining < int64(opts.NetworkTimeoutMilliseconds) {
			opts.NetworkTimeoutMilliseconds = uint32(remaining)
		}
	}
	if doc.Options.OmitBackground {
		opts.BackgroundRGBA = 0
	}
	img, err := b.native.RenderHTML(doc.HTML, doc.BaseURL, opts)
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

// Close 释放当前任务槽持有的原生 Context。
func (b *Backend) Close() error {
	b.native.Close()
	return nil
}
