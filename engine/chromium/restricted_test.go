//go:build integration

package chromium_test

import (
	"bytes"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/AlonaBot/htmlrender"
	"github.com/AlonaBot/htmlrender/engine/chromium"
)

// TestRestrictedRendering 用截图检查页面脚本，用独立监听端检查资源访问。
func TestRestrictedRendering(t *testing.T) {
	// 1. 让所有外部引用指向同一监听端，关闭浏览器后再结束监听。
	probe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected resource request: %s", r.URL)
	}))
	defer probe.Close()
	renderer, err := htmlrender.New(htmlrender.Config{DefaultEngine: htmlrender.Chromium, Engines: map[htmlrender.EngineName]htmlrender.EngineConfig{
		htmlrender.Chromium: {New: chromium.New(os.Getenv("CHROME_BIN"))},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := renderer.Close(); err != nil {
			t.Error(err)
		}
	}()

	// 2. 静态标记为绿色，任何脚本或错误事件执行都会将它改成红色。
	markup := strings.ReplaceAll(`<style>@import url(PROBE/import); body{background:url(PROBE/css)}</style>
<link rel="stylesheet" href="PROBE/style">
<div id="marker" style="position:fixed;inset:0;background:lime;z-index:1"></div>
<script>document.getElementById('marker').style.background='red'</script>
<img src="PROBE/image" onerror="document.getElementById('marker').style.background='red'">
<iframe src="PROBE/frame"></iframe>
<svg><svg><image href="PROBE/svg"/><use href="PROBE/icon#id"/></svg></svg>`, "PROBE", probe.URL)
	for _, request := range []htmlrender.Request{{HTML: markup}, {Markdown: markup}} {
		request.Restricted = true
		request.Options = htmlrender.Options{ViewportOnly: true, ViewportWidth: 64, ViewportHeight: 64}
		result, err := renderer.Render(t.Context(), request)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(result.ImageBytes))
		if err != nil {
			t.Fatal(err)
		}
		if r, g, b, _ := img.At(32, 32).RGBA(); r != 0 || g != 65535 || b != 0 {
			t.Fatalf("expected static green marker, got %v", img.At(32, 32))
		}
	}
}
