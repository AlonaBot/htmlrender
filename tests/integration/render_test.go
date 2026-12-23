//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/AlonaBot/htmlrender"
	"github.com/AlonaBot/htmlrender/client"
	"github.com/AlonaBot/htmlrender/engine/blitz"
	"github.com/AlonaBot/htmlrender/engine/chromium"
	"github.com/AlonaBot/htmlrender/server"
	card "github.com/AlonaBot/htmlrender/tests/testdata/card"
)

// TestChromiumResourceErrors 验证图标缺失不影响截图，脚本缺失仍报告状态码和地址。
func TestChromiumResourceErrors(t *testing.T) {
	var iconRequested atomic.Bool
	assets := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/favicon.ico" {
			iconRequested.Store(true)
		}
		http.NotFound(w, req)
	}))
	defer assets.Close()
	r, err := htmlrender.New(htmlrender.Config{DefaultEngine: htmlrender.Chromium, Engines: map[htmlrender.EngineName]htmlrender.EngineConfig{
		htmlrender.Chromium: {New: chromium.New(os.Getenv("CHROME_BIN"))},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()

	if _, err := r.Render(t.Context(), htmlrender.Request{BaseURL: assets.URL + "/", HTML: `<link rel="icon" href="/favicon.ico">test`}); err != nil {
		t.Fatal(err)
	}
	if !iconRequested.Load() {
		t.Fatal("missing icon request")
	}

	script := assets.URL + "/missing.js"
	_, err = r.Render(t.Context(), htmlrender.Request{BaseURL: assets.URL + "/", HTML: `<script src="` + script + `"></script>`})
	if err == nil || !strings.Contains(err.Error(), "HTTP 404 for "+script) {
		t.Fatalf("expected HTTP 404 for %s, got %v", script, err)
	}
}

// TestRendering 验证本地与 HTTP 经两个真实引擎输出一致的尺寸与透明边界。
func TestRendering(t *testing.T) {
	r, err := htmlrender.New(htmlrender.Config{Engines: map[htmlrender.EngineName]htmlrender.EngineConfig{
		htmlrender.Blitz:    {New: blitz.New()},
		htmlrender.Chromium: {New: chromium.New(os.Getenv("CHROME_BIN"))},
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	service := httptest.NewServer(server.New(r, server.Config{Token: "integration-secret"}))
	defer service.Close()
	remote, err := client.New(client.Config{Endpoint: service.URL, Token: "integration-secret"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := remote.Close(); err != nil {
			t.Error(err)
		}
	}()
	assets, err := htmlrender.AssetsFromFS(card.Files)
	if err != nil {
		t.Fatal(err)
	}
	callers := []struct {
		name   string
		render func(context.Context, htmlrender.Request) (htmlrender.Result, error)
	}{{"local", r.Render}, {"http", remote.Render}}
	for _, engine := range []htmlrender.EngineName{htmlrender.Blitz, htmlrender.Chromium} {
		for _, caller := range callers {
			t.Run(string(engine)+"/"+caller.name, func(t *testing.T) {
				result, err := caller.render(context.Background(), htmlrender.Request{
					HTML: card.HTML, Assets: assets, Engine: engine,
					Options: htmlrender.Options{ViewportWidth: 800, DeviceScaleFactor: 1.3, Selector: "#card", Transparent: true},
				})
				if err != nil {
					t.Fatal(err)
				}
				img, err := png.Decode(bytes.NewReader(result.ImageBytes))
				if err != nil {
					t.Fatal(err)
				}
				if result.Width != 832 || result.Height != 598 || img.Bounds().Dx() != result.Width || img.Bounds().Dy() != result.Height || result.Engine != engine {
					t.Fatalf("result metadata: width=%d height=%d engine=%s decoded=%v", result.Width, result.Height, result.Engine, img.Bounds())
				}
				if _, _, _, alpha := img.At(0, 0).RGBA(); alpha != 0 {
					t.Fatalf("rounded corner alpha = %d", alpha)
				}
				if directory := os.Getenv("HTMLRENDER_OUTPUT_DIR"); directory != "" {
					if err := os.MkdirAll(directory, 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(directory, string(engine)+"-"+caller.name+".png"), result.ImageBytes, 0644); err != nil {
						t.Fatal(err)
					}
				}
				t.Logf("%s: %dx%d, %d bytes, %s", result.Engine, result.Width, result.Height, len(result.ImageBytes), result.Duration)
			})
		}
	}
	if err := remote.Close(); err != nil {
		t.Fatal(err)
	}
	other, err := client.New(client.Config{Endpoint: service.URL, Token: "integration-secret"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := other.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := other.Render(context.Background(), htmlrender.Request{HTML: "<h1>still running</h1>"}); err != nil {
		t.Fatal(err)
	}
}
