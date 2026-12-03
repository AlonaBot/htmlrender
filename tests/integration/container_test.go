//go:build container

package integration_test

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlonaBot/htmlrender"
	"github.com/AlonaBot/htmlrender/client"
	card "github.com/AlonaBot/htmlrender/tests/testdata/card"
)

// TestContainerRendering 验证部署镜像的双引擎渲染与错误传播。
func TestContainerRendering(t *testing.T) {
	endpoint, token := os.Getenv("HTMLRENDER_TEST_ENDPOINT"), os.Getenv("HTMLRENDER_TOKEN")
	connection, err := client.New(client.Config{Endpoint: endpoint, Token: token})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := connection.Close(); err != nil {
			t.Error(err)
		}
	}()
	assets, err := htmlrender.AssetsFromFS(card.Files)
	if err != nil {
		t.Fatal(err)
	}

	// 1. 同一份中文、字体和图片通过容器内两个真实引擎完成渲染。
	for _, engine := range []htmlrender.EngineName{htmlrender.Blitz, htmlrender.Chromium} {
		t.Run(string(engine), func(t *testing.T) {
			result, err := connection.Render(context.Background(), htmlrender.Request{
				HTML: card.HTML, Assets: assets, Engine: engine,
				Options: htmlrender.Options{ViewportWidth: 800, Selector: "#card", Transparent: true},
			})
			if err != nil {
				t.Fatal(err)
			}
			image, err := png.Decode(bytes.NewReader(result.ImageBytes))
			if err != nil {
				t.Fatal(err)
			}
			if result.Engine != engine || result.Width != 640 || result.Height != 460 || image.Bounds().Dx() != result.Width || image.Bounds().Dy() != result.Height {
				t.Fatalf("unexpected render: engine=%s size=%dx%d decoded=%v", result.Engine, result.Width, result.Height, image.Bounds())
			}
			if directory := os.Getenv("HTMLRENDER_OUTPUT_DIR"); directory != "" {
				if err := os.MkdirAll(directory, 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(directory, "container-"+string(engine)+".png"), result.ImageBytes, 0644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}

	// 2. 非法引擎经过真实 HTTP 边界返回原始状态与错误原因。
	_, err = connection.Render(context.Background(), htmlrender.Request{HTML: "<h1>invalid</h1>", Engine: "unknown"})
	var responseError *client.HTTPError
	if !errors.As(err, &responseError) || responseError.StatusCode != http.StatusBadRequest || !strings.Contains(responseError.Body, "unknown engine") {
		t.Fatalf("unexpected engine error: %v", err)
	}
}
