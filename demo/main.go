// demo 将同一组输入分别交给两个引擎，并输出可直接检查的图片。
package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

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
	r, err := t2i.New(t2i.Config{DefaultEngine: t2i.Blitz, Engines: map[string]t2i.EngineConfig{t2i.Blitz: {New: blitz.New}, t2i.Chromium: {New: chromium.Factory("")}}})
	if err != nil {
		return err
	}
	defer func() {
		if err := r.Close(); err != nil {
			returnErr = errors.Join(returnErr, err)
		}
	}()
	if err := os.MkdirAll("demo/output", 0755); err != nil {
		return err
	}
	fixtures, err := filepath.Abs("demo/fixtures")
	if err != nil {
		return err
	}
	base := (&url.URL{Scheme: "file", Path: filepath.ToSlash(fixtures) + "/"}).String()
	long := "# 一篇完整的长文\n\n这张图片用于检查超过 4000 像素后的内容是否仍然完整。\n\n"
	for i := 1; i <= 18; i++ {
		long += fmt.Sprintf("## %02d · 共享渲染，持续服务\n\n", i) + strings.Repeat("插件把内容交给同一套服务，渲染器保留初始化后的字体与运行时。中文段落随着页面宽度自然换行，每一节都应完整保留。", 3) + "\n\n"
	}
	long += "## 文末标记：全部内容已保留\n\nEND OF DOCUMENT\n"
	type sample struct {
		name, file            string
		width, height         int
		markdown, transparent bool
	}
	samples := []sample{{"card", "card.html", 800, 720, false, false}, {"table-code", "table-code.md", 800, 720, true, false}, {"long", "", 800, 720, true, false}, {"fonts-image", "fonts-image.html", 800, 650, false, false}, {"transparent", "transparent.html", 640, 300, false, true}}
	for _, engine := range []string{t2i.Blitz, t2i.Chromium} {
		for _, sample := range samples {
			content := long
			if sample.file != "" {
				data, err := os.ReadFile(filepath.Join(fixtures, sample.file))
				if err != nil {
					return err
				}
				content = string(data)
			}
			request := t2i.Request{Engine: engine, BaseURL: base, Options: t2i.Options{Width: sample.width, Height: sample.height, OmitBackground: sample.transparent}}
			if sample.markdown {
				request.Markdown = content
			} else {
				request.HTML = content
			}
			started := time.Now()
			result, err := r.Render(context.Background(), request)
			if err != nil {
				return fmt.Errorf("%s/%s: %w", engine, sample.name, err)
			}
			path := filepath.Join("demo/output", sample.name+"-"+engine+".png")
			if err := os.WriteFile(path, result.Data, 0644); err != nil {
				return err
			}
			fmt.Printf("%-10s %-12s %4d × %-5d %9s %s\n", engine, sample.name, result.Width, result.Height, time.Since(started).Round(time.Millisecond), path)
		}
		card, err := os.ReadFile(filepath.Join(fixtures, "card.html"))
		if err != nil {
			return err
		}
		var elapsed []time.Duration
		for range 5 {
			result, err := r.Render(context.Background(), t2i.Request{Engine: engine, HTML: string(card), BaseURL: base, Options: t2i.Options{Width: 800, Height: 720}})
			if err != nil {
				return err
			}
			elapsed = append(elapsed, result.Duration)
		}
		sort.Slice(elapsed, func(i, j int) bool { return elapsed[i] < elapsed[j] })
		fmt.Printf("%-10s card warm median (5 renders): %s\n", engine, elapsed[2].Round(time.Millisecond))
	}
	script, err := os.ReadFile(filepath.Join(fixtures, "script.html"))
	if err != nil {
		return err
	}
	result, err := r.Render(context.Background(), t2i.Request{Engine: t2i.Chromium, HTML: string(script), Options: t2i.Options{Width: 800, Height: 300}})
	if err != nil {
		return err
	}
	return os.WriteFile("demo/output/script-chromium.png", result.Data, 0644)
}
