package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/AlonaBot/htmlrender"
	"github.com/AlonaBot/htmlrender/backend/blitz"
	"github.com/AlonaBot/htmlrender/backend/chromium"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() (returnErr error) {
	// 宿主创建一次，传给需要出图的各个插件。
	r, err := t2i.New(t2i.Config{Engines: map[string]t2i.EngineConfig{
		t2i.Blitz:    {New: blitz.New},
		t2i.Chromium: {New: chromium.Factory("")},
	}})
	if err != nil {
		return err
	}
	defer func() { returnErr = errors.Join(returnErr, r.Close()) }()
	result, err := r.Render(context.Background(), t2i.Request{Markdown: "# 来自 Go 库的图片\n\n同一个 Renderer 可以在多个插件之间共享。", Engine: t2i.Blitz})
	if err != nil {
		return err
	}
	return os.WriteFile("embedded.png", result.Data, 0644)
}
