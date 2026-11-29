// Package blitz 提供 CPU 渲染后端，使用修补过的 xo/blitz-c 桥接。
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

type Backend struct{ native *blitznative.Context }

func New() (t2i.Backend, error) {
	ctx, err := blitznative.New(0)
	if err != nil {
		return nil, err
	}
	return &Backend{native: ctx}, nil
}

func (b *Backend) Render(ctx context.Context, doc t2i.Document) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	opts := blitznative.DefaultOptions()
	if uint64(doc.Options.Width) > math.MaxUint32 || uint64(doc.Options.Height) > math.MaxUint32 {
		return nil, &t2i.InputError{Message: "Blitz viewport dimensions exceed uint32"}
	}
	opts.Width, opts.Height = uint32(doc.Options.Width), uint32(doc.Options.Height)
	opts.Scale = float32(doc.Options.DPR)
	// 使用引擎实际像素上限，避免沿用桥接默认 4000 CSS px 的长图上限。
	maxHeight := math.Floor(65532 / float64(opts.Scale))
	if maxHeight < 1 || maxHeight > math.MaxUint32 {
		return nil, &t2i.InputError{Message: "Blitz scale is outside supported dimension range"}
	}
	opts.MaxHeight = uint32(maxHeight)
	opts.FitContentHeight = doc.Options.FullPage == nil || *doc.Options.FullPage
	opts.Selector = doc.Options.Selector
	opts.NetTimeoutMillis = uint32(doc.Options.ResourceTimeoutMS)
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline).Milliseconds()
		if remaining < 1 {
			return nil, context.DeadlineExceeded
		}
		if remaining < int64(opts.NetTimeoutMillis) {
			opts.NetTimeoutMillis = uint32(remaining)
		}
	}
	if doc.Options.OmitBackground {
		opts.BackgroundRGBA = 0
	}
	img, err := b.native.RenderHTML(doc.HTML, doc.BaseURL, opts)
	if err != nil {
		var nativeError *blitznative.Error
		if errors.As(err, &nativeError) && nativeError.Code == -1 {
			return nil, &t2i.InputError{Message: err.Error()}
		}
		return nil, fmt.Errorf("native: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return img, nil
}

func (b *Backend) Close() error { return b.native.Close() }
