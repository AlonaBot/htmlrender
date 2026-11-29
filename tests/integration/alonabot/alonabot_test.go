//go:build integration

package alonabot_test

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/AlonaBot/AlonaBot/plugintest"
	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/media"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	render "github.com/AlonaBot/htmlrender/sdk/alonabot"
	"github.com/AlonaBot/htmlrender/sdk/alonabot/plugin"
	"github.com/AlonaBot/htmlrender/sdk/backend/chromium"
	"github.com/AlonaBot/htmlrender/sdk/htmlrender"
	"github.com/AlonaBot/htmlrender/sdk/httpapi"
	"github.com/AlonaBot/htmlrender/tests/testdata/profilecard"
)

// 真实 Core、两个插件和测试 Adapter 共同验证配置调用、远程渲染与大图媒体上传。
func TestProfileCard(t *testing.T) {
	r, err := htmlrender.New(htmlrender.Config{DefaultEngine: htmlrender.Chromium, Engines: map[string]htmlrender.EngineConfig{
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
	api, err := httpapi.New(r, httpapi.Config{DataDir: t.TempDir(), Token: "core-integration-token"})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api)
	defer server.Close()
	provider, profile := plugin.New(), profilecard.New()
	// 随机 RGB 图经浏览器真实截图，生成超过媒体内联阈值的有效 PNG。
	noise := image.NewNRGBA(image.Rect(0, 0, 900, 600))
	if _, err := rand.Read(noise.Pix); err != nil {
		t.Fatal(err)
	}
	for i := 3; i < len(noise.Pix); i += 4 {
		noise.Pix[i] = 255
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, noise); err != nil {
		t.Fatal(err)
	}
	profile.Command("large").Handle(func(c *sdk.Context) error {
		connection, err := render.Connect(c)
		if err != nil {
			return err
		}
		defer connection.Close()
		result, err := connection.Render(c, htmlrender.Request{
			HTML:   `<html><body style="margin:0"><img id="noise" src="noise.png"></body></html>`,
			Assets: map[string][]byte{"noise.png": encoded.Bytes()}, Engine: htmlrender.Chromium,
			Options: htmlrender.Options{Width: 900, Height: 600, Selector: "#noise"},
		})
		if err != nil {
			return err
		}
		if len(result.Data) <= 1<<20 {
			t.Errorf("large render only has %d bytes", len(result.Data))
		}
		segment, err := media.Image(c, result.Data)
		if err != nil {
			return err
		}
		_, err = c.Send(segment)
		return err
	})
	configuration, err := json.Marshal(map[string]string{"endpoint": server.URL, "token": "core-integration-token"})
	if err != nil {
		t.Fatal(err)
	}
	h := plugintest.Start(t, plugintest.Plugin(provider), plugintest.Plugin(profile),
		plugintest.Config(provider, string(configuration)), plugintest.Config(profile, `{"engine":"chromium"}`))
	user := plugintest.User{ID: "alice"}
	for _, command := range []string{"/profile Flan", "/large"} {
		result := h.Text(plugintest.Group("cards"), user, command)
		result.RequireReply(t, "")
		if len(result.Sends[0].Media) != 1 {
			t.Fatalf("media for %s: %+v", command, result.Sends[0].Media)
		}
		captured := result.Sends[0].Media[0]
		img, _, err := captured.Image()
		if err != nil {
			t.Fatal(err)
		}
		if command == "/profile Flan" && img.Bounds().Size() != image.Pt(640, 460) {
			t.Fatalf("profile bounds: %v", img.Bounds())
		}
		if command == "/large" {
			segment, ok := result.Sends[0].Chain[0].(message.ImageSegment)
			if !ok || segment.Source.MediaRef == "" || len(captured.Data) <= 1<<20 || img.Bounds().Size() != image.Pt(900, 600) {
				t.Fatalf("large image: segment=%+v bytes=%d bounds=%v", segment, len(captured.Data), img.Bounds())
			}
		}
	}
}
