// Package client 提供无需 CGO 的 htmlrender HTTP 客户端。
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/AlonaBot/htmlrender/internal/renderhttp"
	"github.com/AlonaBot/htmlrender/sdk/htmlrender"
)

// HTTPError 保留服务响应状态和完整错误正文。
type HTTPError struct {
	StatusCode int
	Body       string
}

// Error 返回服务状态码及未经截断的响应正文。
func (e *HTTPError) Error() string {
	return fmt.Sprintf("htmlrender HTTP %d: %s", e.StatusCode, e.Body)
}

// Config 指定独立服务地址与可选 Bearer 凭据。
type Config struct {
	Endpoint string
	Token    string
}

// Client 通过 HTTP 请求图片，可被多个 goroutine 共享。
type Client struct {
	endpoint   string
	token      string
	httpClient *http.Client
}

// New 创建持有配置快照和独立连接池的客户端。
func New(config Config) (*Client, error) {
	u, err := url.Parse(config.Endpoint)
	if err != nil {
		return nil, err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid HTTP endpoint %q", config.Endpoint)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	return &Client{endpoint: strings.TrimRight(config.Endpoint, "/"), token: config.Token, httpClient: &http.Client{Transport: transport}}, nil
}

// Render 提交与本地 Renderer 相同的请求，返回图片和实际引擎信息。
func (c *Client) Render(ctx context.Context, request htmlrender.Request) (result htmlrender.Result, returnErr error) {
	// 1. 编码请求并附带调用方配置的服务凭据。
	body, err := json.Marshal(request)
	if err != nil {
		return htmlrender.Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+renderhttp.RenderPath, bytes.NewReader(body))
	if err != nil {
		return htmlrender.Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	response, err := c.httpClient.Do(req)
	if err != nil {
		return htmlrender.Result{}, err
	}
	defer func() { returnErr = errors.Join(returnErr, response.Body.Close()) }()
	// 2. 完整读取响应后保留错误正文，成功时解析服务实际返回的图片元数据。
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return htmlrender.Result{}, err
	}
	if response.StatusCode != http.StatusOK {
		return htmlrender.Result{}, &HTTPError{response.StatusCode, string(data)}
	}
	width, err := strconv.Atoi(response.Header.Get(renderhttp.ImageWidthHeader))
	if err != nil {
		return htmlrender.Result{}, fmt.Errorf("invalid %s: %w", renderhttp.ImageWidthHeader, err)
	}
	height, err := strconv.Atoi(response.Header.Get(renderhttp.ImageHeightHeader))
	if err != nil {
		return htmlrender.Result{}, fmt.Errorf("invalid %s: %w", renderhttp.ImageHeightHeader, err)
	}
	elapsed, err := time.ParseDuration(response.Header.Get(renderhttp.DurationHeader))
	if err != nil {
		return htmlrender.Result{}, fmt.Errorf("invalid %s: %w", renderhttp.DurationHeader, err)
	}
	return htmlrender.Result{ImageBytes: data, MediaType: response.Header.Get("Content-Type"), Width: width, Height: height, Engine: response.Header.Get(renderhttp.EngineHeader), Duration: elapsed}, nil
}

// Close 释放此客户端的空闲连接；共享服务保持运行。
func (c *Client) Close() error { c.httpClient.CloseIdleConnections(); return nil }
