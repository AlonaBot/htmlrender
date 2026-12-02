// Package httpapi 将共享 Renderer 暴露为通用与 AstrBot 风格的 HTTP 接口。
package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/AlonaBot/htmlrender/sdk/htmlrender"
)

// Config 指定可选的持久化图片目录与 Bearer 凭据。
type Config struct {
	DataDir string // AstrBot json=true 时使用；为空时仅返回图片字节。
	Token   string
}

// API 为共享渲染器提供 HTTP 入口。
type API struct {
	renderer *htmlrender.Renderer
	dataDir  string
	mux      *http.ServeMux
	token    string
}

// New 注册通用渲染、AstrBot 和健康检查入口。
func New(renderer *htmlrender.Renderer, config Config) (*API, error) {
	a := &API{renderer: renderer, dataDir: config.DataDir, mux: http.NewServeMux(), token: config.Token}
	a.mux.HandleFunc("POST /v1/render", a.render)
	a.mux.HandleFunc("POST /text2img/generate", a.generate)
	a.mux.HandleFunc("GET /text2img/data/{id}", a.image)
	a.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		engines := renderer.Status()
		status := http.StatusOK
		for _, engine := range engines {
			if engine.State == "failed" {
				status = http.StatusServiceUnavailable
			}
		}
		writeJSON(w, status, map[string]any{"version": "0.1.0", "engines": engines})
	})
	return a, nil
}

// ServeHTTP 检查渲染及取图凭据；健康检查只返回引擎状态。
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a.token != "" && r.URL.Path != "/healthz" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+a.token)) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"code": 1, "message": "invalid bearer token", "data": map[string]any{}})
		return
	}
	a.mux.ServeHTTP(w, r)
}

func decode(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return &htmlrender.InputError{Message: err.Error()}
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return &htmlrender.InputError{Message: "request must contain one JSON object"}
	}
	return nil
}

func (a *API) render(w http.ResponseWriter, r *http.Request) {
	var request htmlrender.Request
	if err := decode(r, &request); err != nil {
		writeError(w, err)
		return
	}
	result, err := a.renderer.Render(r.Context(), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeImage(w, result)
}

type astrOptions struct {
	htmlrender.Options
	ScaleLevel string   `json:"device_scale_factor_level,omitempty"`
	Scale      string   `json:"scale,omitempty"`
	Timeout    *float64 `json:"timeout,omitempty"`
}

type generateRequest struct {
	HTML         string            `json:"html,omitempty"`
	Markdown     string            `json:"markdown,omitempty"`
	BaseURL      string            `json:"base_url,omitempty"`
	Assets       map[string][]byte `json:"assets,omitempty"`
	Engine       string            `json:"engine,omitempty"`
	Options      astrOptions       `json:"options,omitempty"`
	JSON         bool              `json:"json,omitempty"`
	Template     *string           `json:"tmpl,omitempty"`
	TemplateName *string           `json:"tmplname,omitempty"`
	TemplateData map[string]any    `json:"tmpldata,omitempty"`
}

func (a *API) generate(w http.ResponseWriter, r *http.Request) {
	var request generateRequest
	if err := decode(r, &request); err != nil {
		writeError(w, err)
		return
	}
	if request.Template != nil || request.TemplateName != nil || request.TemplateData != nil {
		writeError(w, &htmlrender.InputError{Message: "render templates in the caller and submit html"})
		return
	}
	if request.JSON {
		if a.dataDir == "" {
			writeError(w, &htmlrender.InputError{Message: "json=true requires a configured data directory"})
			return
		}
		if err := os.MkdirAll(a.dataDir, 0700); err != nil {
			writeError(w, err)
			return
		}
	}
	opts := request.Options.Options
	if level := request.Options.ScaleLevel; level != "" {
		switch level {
		case "normal":
			opts.DPR = 1
		case "high":
			opts.DPR = 1.3
		case "ultra":
			opts.DPR = 1.8
		default:
			writeError(w, &htmlrender.InputError{Message: "unknown device_scale_factor_level"})
			return
		}
	}
	if scale := request.Options.Scale; scale != "" {
		switch scale {
		case "css":
			opts.DPR = 1
		case "device":
		default:
			writeError(w, &htmlrender.InputError{Message: "scale must be css or device"})
			return
		}
	}
	ctx := r.Context()
	if timeout := request.Options.Timeout; timeout != nil {
		if *timeout <= 0 || *timeout > float64((1<<63-1)/int64(time.Millisecond)) {
			writeError(w, &htmlrender.InputError{Message: "timeout must be positive milliseconds within duration range"})
			return
		}
		var cancel func()
		ctx, cancel = context.WithTimeout(ctx, time.Duration(*timeout*float64(time.Millisecond)))
		defer cancel()
	}
	result, err := a.renderer.Render(ctx, htmlrender.Request{HTML: request.HTML, Markdown: request.Markdown, BaseURL: request.BaseURL, Assets: request.Assets, Engine: request.Engine, Options: opts})
	if err != nil {
		writeError(w, err)
		return
	}
	if !request.JSON {
		writeImage(w, result)
		return
	}
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		writeError(w, err)
		return
	}
	ext := ".png"
	if result.MediaType == "image/jpeg" {
		ext = ".jpeg"
	}
	id := hex.EncodeToString(idBytes) + ext
	if err := os.WriteFile(filepath.Join(a.dataDir, id), result.Data, 0600); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"code": 0, "message": "success", "data": map[string]string{"id": "data/" + id}})
}

var imageID = regexp.MustCompile(`^[0-9a-f]{32}\.(png|jpeg)$`)

func (a *API) image(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if a.dataDir == "" || !imageID.MatchString(id) {
		writeJSON(w, 404, map[string]any{"code": 1, "message": "file not found", "data": map[string]any{}})
		return
	}
	file, err := os.Open(filepath.Join(a.dataDir, id))
	if errors.Is(err, fs.ErrNotExist) {
		writeJSON(w, 404, map[string]any{"code": 1, "message": "file not found", "data": map[string]any{}})
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeError(w, err)
		return
	}
	media := "image/png"
	if filepath.Ext(id) == ".jpeg" {
		media = "image/jpeg"
	}
	w.Header().Set("Content-Type", media)
	http.ServeContent(w, r, id, info.ModTime(), file)
}

func writeImage(w http.ResponseWriter, result htmlrender.Result) {
	w.Header().Set("Content-Type", result.MediaType)
	w.Header().Set("X-Image-Width", strconv.Itoa(result.Width))
	w.Header().Set("X-Image-Height", strconv.Itoa(result.Height))
	w.Header().Set("X-Render-Engine", result.Engine)
	w.Header().Set("X-Render-Duration", result.Duration.String())
	w.WriteHeader(200)
	if _, err := w.Write(result.Data); err != nil {
		fmt.Fprintf(os.Stderr, "write image response: %v\n", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	status := 500
	var input *htmlrender.InputError
	if errors.As(err, &input) {
		status = 400
	}
	writeJSON(w, status, map[string]any{"code": 1, "message": err.Error(), "data": map[string]any{}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		fmt.Fprintf(os.Stderr, "write HTTP response: %v\n", err)
	}
}
