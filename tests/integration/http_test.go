package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AlonaBot/htmlrender/sdk/client"
	"github.com/AlonaBot/htmlrender/sdk/htmlrender"
	"github.com/AlonaBot/htmlrender/sdk/httpapi"
)

type pixels struct{}

func (pixels) Render(context.Context, htmlrender.Document) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 3, 2)), nil
}

// TestBearerAndAssetBoundary 验证图片入口的凭据要求与资源路径校验。
func TestBearerAndAssetBoundary(t *testing.T) {
	r, err := htmlrender.New(htmlrender.Config{Engines: map[string]htmlrender.EngineConfig{htmlrender.Blitz: {New: func() (htmlrender.Backend, error) { return pixels{}, nil }}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	api := httpapi.New(r, httpapi.Config{ImageDirectory: t.TempDir(), Token: "test-secret"})
	server := httptest.NewServer(api)
	defer server.Close()
	for _, path := range []string{"/v1/render", "/text2img/generate", "/text2img/data/0123456789abcdef0123456789abcdef.png"} {
		response, err := http.Post(server.URL+path, "application/json", strings.NewReader(`{"html":"hello"}`))
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s: HTTP %d", path, response.StatusCode)
		}
	}
	health, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(health.Body)
	if err := health.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if err != nil || health.StatusCode != 200 || strings.Contains(string(data), "test-secret") {
		t.Fatalf("health: status=%d body=%s error=%v", health.StatusCode, data, err)
	}
	c, err := client.New(client.Config{Endpoint: server.URL, Token: "test-secret"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := c.Render(context.Background(), htmlrender.Request{HTML: "hello"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../secret", "/secret", `C:\secret`, "nested/../secret"} {
		_, err := c.Render(context.Background(), htmlrender.Request{HTML: "hello", Assets: map[string][]byte{name: []byte("secret")}})
		var response *client.HTTPError
		if !errors.As(err, &response) || response.StatusCode != 400 || !strings.Contains(response.Body, "asset path") {
			t.Fatalf("asset %q: %v", name, err)
		}
	}
}
func (pixels) Close() error { return nil }

// TestAstrBotImageReference 验证 AstrBot JSON 信封、相对引用与持久化图片读取。
func TestAstrBotImageReference(t *testing.T) {
	r, err := htmlrender.New(htmlrender.Config{Engines: map[string]htmlrender.EngineConfig{htmlrender.Blitz: {New: func() (htmlrender.Backend, error) { return pixels{}, nil }}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	api := httpapi.New(r, httpapi.Config{ImageDirectory: t.TempDir()})
	server := httptest.NewServer(api)
	defer server.Close()
	response, err := http.Post(server.URL+"/text2img/generate", "application/json", strings.NewReader(`{"html":"<h1>hello</h1>","json":true}`))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	var body struct {
		Code           int    `json:"code"`
		Message        string `json:"message"`
		ImageReference struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 || body.Code != 0 || body.Message != "success" || !strings.HasPrefix(body.ImageReference.ID, "data/") {
		t.Fatalf("unexpected reference: status=%d body=%+v", response.StatusCode, body)
	}
	stored, err := http.Get(server.URL + "/text2img/" + body.ImageReference.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := stored.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	if stored.StatusCode != 200 || stored.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("stored image: HTTP %d, %s", stored.StatusCode, stored.Header.Get("Content-Type"))
	}
	img, err := png.Decode(stored.Body)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 3, 2) {
		t.Fatalf("stored image bounds: %v", img.Bounds())
	}
}
