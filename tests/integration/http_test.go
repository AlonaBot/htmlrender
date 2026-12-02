package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AlonaBot/htmlrender"
	"github.com/AlonaBot/htmlrender/client"
	"github.com/AlonaBot/htmlrender/server"
)

type pixels struct{}

func (pixels) Render(context.Context, htmlrender.Page) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 3, 2)), nil
}

// TestBearerAndAssetBoundary 验证渲染入口的凭据要求、错误正文与资源路径校验。
func TestBearerAndAssetBoundary(t *testing.T) {
	r, err := htmlrender.New(htmlrender.Config{Engines: map[htmlrender.EngineName]htmlrender.EngineConfig{htmlrender.Blitz: {New: func() (htmlrender.Engine, error) { return pixels{}, nil }}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	service := httptest.NewServer(server.New(r, server.Config{Token: "test-secret"}))
	defer service.Close()
	response, err := http.Post(service.URL+"/v1/render", "application/json", strings.NewReader(`{"html":"hello"}`))
	if err != nil {
		t.Fatal(err)
	}
	var unauthorized struct {
		Error string `json:"error"`
	}
	decodeErr := json.NewDecoder(response.Body).Decode(&unauthorized)
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if decodeErr != nil || response.StatusCode != http.StatusUnauthorized || unauthorized.Error == "" {
		t.Fatalf("unauthorized render: HTTP %d body=%+v error=%v", response.StatusCode, unauthorized, decodeErr)
	}
	health, err := http.Get(service.URL + "/healthz")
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
	c, err := client.New(client.Config{Endpoint: service.URL, Token: "test-secret"})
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

// TestOptionsJSON 验证 ResourceTimeout 以毫秒整数往返，并保留未知字段与范围校验。
func TestOptionsJSON(t *testing.T) {
	data, err := json.Marshal(htmlrender.Options{ResourceTimeout: 1500 * time.Millisecond, Format: htmlrender.JPEG})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"resource_timeout_ms":1500`) || !strings.Contains(string(data), `"format":"jpeg"`) {
		t.Fatalf("encoded options: %s", data)
	}
	var decoded htmlrender.Options
	if err := json.Unmarshal(data, &decoded); err != nil || decoded.ResourceTimeout != 1500*time.Millisecond || decoded.Format != htmlrender.JPEG {
		t.Fatalf("decoded options: %+v error=%v", decoded, err)
	}
	if _, err := json.Marshal(htmlrender.Options{ResourceTimeout: 1500 * time.Microsecond}); err == nil {
		t.Fatal("fractional milliseconds encoded without error")
	}
	for _, input := range []string{`{"resource_timeout_ms":-1}`, `{"resource_timeout_ms":4294967296}`, `{"full_page":true}`} {
		if err := json.Unmarshal([]byte(input), &decoded); err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
}
