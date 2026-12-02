//go:build container

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlonaBot/htmlrender/sdk/client"
	"github.com/AlonaBot/htmlrender/sdk/htmlrender"
	card "github.com/AlonaBot/htmlrender/tests/testdata/card"
)

// TestContainerRendering 验证部署镜像的双引擎、错误传播和数据卷写入权限。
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
	// 1. 同一份中文、字体和图片通过容器内两个真实后端完成渲染。
	for _, engine := range []string{htmlrender.Blitz, htmlrender.Chromium} {
		t.Run(engine, func(t *testing.T) {
			result, err := connection.Render(context.Background(), htmlrender.Request{
				HTML: card.HTML, Assets: assets, Engine: engine,
				Options: htmlrender.Options{Width: 800, Selector: "#card", OmitBackground: true},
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
				if err := os.WriteFile(filepath.Join(directory, "container-"+engine+".png"), result.ImageBytes, 0644); err != nil {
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
	// 3. AstrBot 引用在镜像配置的数据卷中落盘，再经同一服务读取有效 PNG。
	request, err := http.NewRequest(http.MethodPost, endpoint+"/text2img/generate", strings.NewReader(`{"html":"<h1>stored</h1>","json":true}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	var reference struct {
		Code           int    `json:"code"`
		Message        string `json:"message"`
		ImageReference struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&reference); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || reference.Code != 0 || !strings.HasPrefix(reference.ImageReference.ID, "data/") {
		t.Fatalf("unexpected stored reference: status=%d body=%+v", response.StatusCode, reference)
	}
	request, err = http.NewRequest(http.MethodGet, endpoint+"/text2img/"+reference.ImageReference.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	stored, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := stored.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	if stored.StatusCode != http.StatusOK {
		t.Fatalf("stored image status: %d", stored.StatusCode)
	}
	if _, err := png.Decode(stored.Body); err != nil {
		t.Fatal(err)
	}
}
