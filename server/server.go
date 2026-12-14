// Package server 将共享 Renderer 暴露为 HTTP 渲染与健康检查接口。
package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/AlonaBot/htmlrender"
	"github.com/AlonaBot/htmlrender/internal/renderhttp"
)

// Config 指定可选的 Bearer 凭据；为空时不鉴权。
type Config struct {
	Token string
}

// Handler 为共享渲染器提供 HTTP 入口。
type Handler struct {
	renderer *htmlrender.Renderer
	mux      *http.ServeMux
	token    string
}

// New 注册渲染与健康检查入口。
func New(renderer *htmlrender.Renderer, config Config) *Handler {
	h := &Handler{renderer: renderer, mux: http.NewServeMux(), token: config.Token}
	h.mux.HandleFunc(http.MethodPost+" "+renderhttp.RenderPath, h.render)
	h.mux.HandleFunc(http.MethodGet+" "+renderhttp.HealthPath, func(w http.ResponseWriter, r *http.Request) {
		engines := renderer.Status()
		status := http.StatusOK
		for _, engine := range engines {
			if engine.State == htmlrender.EngineFailed {
				status = http.StatusServiceUnavailable
			}
		}
		capabilities := []string{}
		if _, ok := engines[htmlrender.Chromium]; ok {
			capabilities = append(capabilities, "restricted")
		}
		writeJSON(w, status, map[string]any{"version": htmlrender.Version, "engines": engines, "capabilities": capabilities})
	})
	return h
}

// ServeHTTP 检查渲染凭据；健康检查公开版本、能力与引擎状态。
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.token != "" && r.URL.Path != renderhttp.HealthPath && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+h.token)) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeJSON(w, http.StatusUnauthorized, errorBody{"invalid bearer token"})
		return
	}
	h.mux.ServeHTTP(w, r)
}

func decode(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return &htmlrender.InputError{Cause: err}
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err != nil {
			return &htmlrender.InputError{Cause: fmt.Errorf("request must contain one JSON object: %w", err)}
		}
		return &htmlrender.InputError{Cause: errors.New("request must contain one JSON object")}
	}
	return nil
}

func (h *Handler) render(w http.ResponseWriter, r *http.Request) {
	var request htmlrender.Request
	if err := decode(r, &request); err != nil {
		writeError(w, err)
		return
	}
	result, err := h.renderer.Render(r.Context(), request)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", result.MediaType)
	w.Header().Set(renderhttp.WidthHeader, strconv.Itoa(result.Width))
	w.Header().Set(renderhttp.HeightHeader, strconv.Itoa(result.Height))
	w.Header().Set(renderhttp.EngineHeader, string(result.Engine))
	w.Header().Set(renderhttp.DurationHeader, result.Duration.String())
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(result.ImageBytes); err != nil {
		slog.Error(fmt.Sprintf("HTTP server failed to write image response: %v", err))
	}
}

// errorBody 是失败响应的 JSON 正文，Error 保留完整原因。
type errorBody struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	var input *htmlrender.InputError
	if errors.As(err, &input) {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, errorBody{err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error(fmt.Sprintf("HTTP server failed to write JSON response: %v", err))
	}
}
