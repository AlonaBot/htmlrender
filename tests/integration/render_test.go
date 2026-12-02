//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/AlonaBot/htmlrender/sdk/backend/blitz"
	"github.com/AlonaBot/htmlrender/sdk/backend/chromium"
	"github.com/AlonaBot/htmlrender/sdk/client"
	"github.com/AlonaBot/htmlrender/sdk/htmlrender"
	"github.com/AlonaBot/htmlrender/sdk/httpapi"
	card "github.com/AlonaBot/htmlrender/tests/testdata/card"
)

// TestRendering 验证本地与 HTTP 经两个真实引擎输出一致的尺寸与透明边界。
func TestRendering(t *testing.T) {
	r, err := htmlrender.New(htmlrender.Config{Engines: map[string]htmlrender.EngineConfig{
		htmlrender.Blitz:    {New: blitz.New},
		htmlrender.Chromium: {New: chromium.Factory(os.Getenv("CHROME_BIN"))},
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	api := httpapi.New(r, httpapi.Config{ImageDirectory: t.TempDir(), Token: "integration-secret"})
	server := httptest.NewServer(api)
	defer server.Close()
	remote, err := client.New(client.Config{Endpoint: server.URL, Token: "integration-secret"})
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
	for _, engine := range []string{htmlrender.Blitz, htmlrender.Chromium} {
		for _, caller := range callers {
			t.Run(engine+"/"+caller.name, func(t *testing.T) {
				result, err := caller.render(context.Background(), htmlrender.Request{
					HTML: card.HTML, Assets: assets, Engine: engine,
					Options: htmlrender.Options{Width: 800, DeviceScaleFactor: 1.3, Selector: "#card", OmitBackground: true},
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
					if err := os.WriteFile(filepath.Join(directory, engine+"-"+caller.name+".png"), result.ImageBytes, 0644); err != nil {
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
	other, err := client.New(client.Config{Endpoint: server.URL, Token: "integration-secret"})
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
