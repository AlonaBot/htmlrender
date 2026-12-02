//go:build darwin || linux

// Package local 管理同一用户、同一运行目录下的长期驻留服务。
// 客户端和控制通道均不依赖 CGO。
package local

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/AlonaBot/htmlrender/internal/renderhttp"
	"github.com/AlonaBot/htmlrender/sdk/client"
	"github.com/AlonaBot/htmlrender/sdk/htmlrender"
)

// DefaultListenAddress 指定本机渲染服务的默认回环地址。
const DefaultListenAddress = "127.0.0.1:8999"

// TokenEnvironment 指定 CLI 与子进程读取渲染凭据的环境变量名。
const TokenEnvironment = "HTMLRENDER_TOKEN"

// DefaultImageDirectoryName 指定实例运行目录内的默认图片目录。
const DefaultImageDirectoryName = "images"

const (
	shutdownPath        = "/shutdown"
	legacyRuntimeName   = "t2i-go"
	defaultInstanceName = "default"
	controlSocketName   = "control.sock"
	startLockName       = "start.lock"
	instanceLockName    = "instance.lock"
	serviceLogName      = "service.log"
	lockPollInterval    = 25 * time.Millisecond
	// ExtraFiles 从标准输入、输出、错误之后的描述符开始传递。
	readinessDescriptor = 3
)

// ErrAlreadyRunning 表示同一运行目录的实例锁已被其他服务持有。
var ErrAlreadyRunning = errors.New("htmlrender instance is already running")

// Config 指定实例运行位置与引擎设置；Token 只进入请求及子进程环境。
type Config struct {
	RuntimeDirectory   string `json:"runtime_dir"`
	Listen             string `json:"listen"`
	DefaultEngine      string `json:"default_engine"`
	Concurrency        int    `json:"concurrency"`
	ChromiumExecutable string `json:"chrome_path,omitempty"`
	ImageDirectory     string `json:"data_dir,omitempty"`
	Binary             string `json:"-"` // 启动新实例的程序，省略时从 PATH 查找 h2i。
	Token              string `json:"-"` // 仅传给客户端和子进程环境，健康响应省略。
}

// Defaults 补齐本机实例设置，并将 RuntimeDirectory 解析为绝对路径。
func (c Config) Defaults() (Config, error) {
	if c.RuntimeDirectory == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return c, err
		}
		// 保留已有实例和图片的位置，产品命名调整不搬迁运行状态。
		c.RuntimeDirectory = filepath.Join(cache, legacyRuntimeName, defaultInstanceName)
	}
	abs, err := filepath.Abs(c.RuntimeDirectory)
	if err != nil {
		return c, err
	}
	c.RuntimeDirectory = abs
	if c.Listen == "" {
		c.Listen = DefaultListenAddress
	}
	if c.DefaultEngine == "" {
		c.DefaultEngine = htmlrender.Blitz
	}
	if c.Concurrency == 0 {
		c.Concurrency = 1
	}
	if c.Concurrency < 1 {
		return c, errors.New("concurrency must be positive")
	}
	return c, nil
}

// Health 描述当前实例的身份、公开地址和引擎状态。
type Health struct {
	Version    string                             `json:"version"`
	InstanceID string                             `json:"instance_id"`
	ProcessID  int                                `json:"pid"`
	Endpoint   string                             `json:"endpoint"`
	Config     Config                             `json:"config"`
	Engines    map[string]htmlrender.EngineStatus `json:"engines"`
	Error      string                             `json:"error,omitempty"`
}

// Application 将渲染 Handler、状态与关闭动作交给实例运行器持有。
type Application struct {
	Handler http.Handler
	Close   func() error
	Status  func() map[string]htmlrender.EngineStatus
}

func controlClient(dir string) *http.Client {
	return &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(dir, controlSocketName))
	}}}
}

// Status 通过当前用户的私有控制 socket 读取实例快照。
func Status(ctx context.Context, config Config) (status Health, returnErr error) {
	config, err := config.Defaults()
	if err != nil {
		return Health{}, err
	}
	c := controlClient(config.RuntimeDirectory)
	defer c.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://local"+renderhttp.HealthPath, nil)
	if err != nil {
		return Health{}, err
	}
	response, err := c.Do(req)
	if err != nil {
		return Health{}, err
	}
	defer func() { returnErr = errors.Join(returnErr, response.Body.Close()) }()
	if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
		return status, err
	}
	if status.Version == "" || status.InstanceID == "" || status.Endpoint == "" {
		return status, errors.New("invalid htmlrender control response")
	}
	return status, nil
}

// EnsureLocal 只在服务不存在时启动 Binary；已有实例的设置由服务持有。
func EnsureLocal(ctx context.Context, config Config) (connection *client.Client, returnErr error) {
	// 1. 启动锁覆盖探测与创建，已有实例继续使用其当前设置。
	config, err := config.Defaults()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(config.RuntimeDirectory, 0700); err != nil {
		return nil, err
	}
	lock, err := acquire(ctx, filepath.Join(config.RuntimeDirectory, startLockName), true)
	if err != nil {
		return nil, err
	}
	defer func() { returnErr = errors.Join(returnErr, lock.Close()) }()
	for {
		status, statusErr := Status(ctx, config)
		if statusErr == nil {
			return client.New(client.Config{Endpoint: status.Endpoint, Token: config.Token})
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		probe, lockErr := acquire(ctx, filepath.Join(config.RuntimeDirectory, instanceLockName), false)
		if lockErr == nil {
			if err := probe.Close(); err != nil {
				return nil, err
			}
			break
		}
		if !errors.Is(lockErr, ErrAlreadyRunning) {
			return nil, lockErr
		}
		// 前台 serve 可能仍在初始化，等待它发布控制通道或释放锁。
		if err := pause(ctx); err != nil {
			return nil, err
		}
	}
	// 2. 子进程只通过环境接收凭据，通过独立管道报告就绪结果。
	binary := config.Binary
	if binary == "" {
		binary, err = exec.LookPath("h2i")
		if err != nil {
			return nil, fmt.Errorf("locate h2i executable: %w", err)
		}
	}
	binary, err = filepath.Abs(binary)
	if err != nil {
		return nil, err
	}
	logPath := filepath.Join(config.RuntimeDirectory, serviceLogName)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	defer func() { returnErr = errors.Join(returnErr, logFile.Close()) }()
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := reader.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			returnErr = errors.Join(returnErr, err)
		}
	}()
	args := []string{"serve", "--runtime-dir", config.RuntimeDirectory, "--listen", config.Listen, "--default-engine", config.DefaultEngine, "--concurrency", fmt.Sprint(config.Concurrency), "--ready-fd", fmt.Sprint(readinessDescriptor)}
	if config.ChromiumExecutable != "" {
		args = append(args, "--chrome", config.ChromiumExecutable)
	}
	if config.ImageDirectory != "" {
		args = append(args, "--data-dir", config.ImageDirectory)
	}
	command := exec.Command(binary, args...)
	command.Env = append(os.Environ(), TokenEnvironment+"="+config.Token)
	command.Stdout, command.Stderr = logFile, logFile
	command.ExtraFiles = []*os.File{writer}
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	startErr := command.Start()
	closeError := writer.Close()
	if startErr != nil {
		return nil, errors.Join(startErr, closeError)
	}
	if err := errors.Join(closeError, command.Process.Release()); err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() {
		// 取消通过关闭读端打断 Decode；正常结束时读端也可能已由 defer 关闭。
		if err := reader.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			slog.Error(fmt.Sprintf("Local service failed to close readiness pipe: %v", err))
		}
	})
	defer stop()
	var ready Health
	if err := json.NewDecoder(reader).Decode(&ready); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("service startup: %w; log: %s", err, logPath)
	}
	if ready.Error != "" {
		return nil, fmt.Errorf("service startup: %s; log: %s", ready.Error, logPath)
	}
	// 3. 管道确认后读取实际服务地址，客户端拥有独立连接池。
	status, err := Status(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("service readiness: %w", err)
	}
	return client.New(client.Config{Endpoint: status.Endpoint, Token: config.Token})
}

// Stop 仅通过当前用户的 Unix 控制通道关闭对应实例。
func Stop(ctx context.Context, config Config) (returnErr error) {
	config, err := config.Defaults()
	if err != nil {
		return err
	}
	c := controlClient(config.RuntimeDirectory)
	defer c.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://local"+shutdownPath, nil)
	if err != nil {
		return err
	}
	response, err := c.Do(req)
	if err != nil {
		return err
	}
	defer func() { returnErr = errors.Join(returnErr, response.Body.Close()) }()
	if response.StatusCode != http.StatusOK {
		body, readErr := io.ReadAll(response.Body)
		return errors.Join(fmt.Errorf("shutdown HTTP %d: %s", response.StatusCode, body), readErr)
	}
	// 返回时锁已释放，随后 start 可立即创建下一实例。
	for {
		lock, err := acquire(ctx, filepath.Join(config.RuntimeDirectory, instanceLockName), false)
		if err == nil {
			return lock.Close()
		}
		if !errors.Is(err, ErrAlreadyRunning) {
			return err
		}
		if err := pause(ctx); err != nil {
			return err
		}
	}
}

// Run 在获得实例锁后才创建引擎。ready 供启动助手接收确定的就绪结果。
func Run(ctx context.Context, config Config, build func() (Application, error), ready io.Writer) (returnErr error) {
	// 1. 启动错误通过就绪管道返回，实例锁覆盖应用和控制通道的生命周期。
	readySent := false
	defer func() {
		if ready != nil && !readySent && returnErr != nil {
			returnErr = errors.Join(returnErr, json.NewEncoder(ready).Encode(Health{Error: returnErr.Error()}))
		}
	}()
	config, err := config.Defaults()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(config.RuntimeDirectory, 0700); err != nil {
		return err
	}
	lock, err := acquire(ctx, filepath.Join(config.RuntimeDirectory, instanceLockName), false)
	if err != nil {
		return err
	}
	defer func() { returnErr = errors.Join(returnErr, lock.Close()) }()
	listener, err := net.Listen("tcp", config.Listen)
	if err != nil {
		return err
	}
	defer func() {
		// Server.Shutdown 会先关闭监听器，保留其他真实关闭错误。
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			returnErr = errors.Join(returnErr, err)
		}
	}()
	// 2. 获得锁和监听地址后再初始化引擎，关闭顺序由本函数持有。
	application, err := build()
	if err != nil {
		return err
	}
	defer func() { returnErr = errors.Join(returnErr, application.Close()) }()
	socketPath := filepath.Join(config.RuntimeDirectory, controlSocketName)
	if info, err := os.Lstat(socketPath); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("control path is not a socket: %s", socketPath)
		}
		if err := os.Remove(socketPath); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	control, err := net.Listen("unix", socketPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := control.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			returnErr = errors.Join(returnErr, err)
		}
	}()
	if err := os.Chmod(socketPath, 0600); err != nil {
		return err
	}
	address := listener.Addr().String()
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	endpoint := "http://" + net.JoinHostPort(host, port)
	instanceID := rand.Text()
	health := func(w http.ResponseWriter, r *http.Request) {
		engines := application.Status()
		w.Header().Set("Content-Type", "application/json")
		for _, engine := range engines {
			if engine.State == htmlrender.EngineFailed {
				w.WriteHeader(http.StatusServiceUnavailable)
				break
			}
		}
		if err := json.NewEncoder(w).Encode(Health{Version: htmlrender.Version, InstanceID: instanceID, ProcessID: os.Getpid(), Endpoint: endpoint, Config: config, Engines: engines}); err != nil {
			slog.Error(fmt.Sprintf("Local service failed to write health response: %v", err))
		}
	}
	// 3. 公共 HTTP 提供渲染，私有 socket 提供状态和停止请求。
	stop := make(chan struct{})
	var stopOnce sync.Once
	controlMux := http.NewServeMux()
	controlMux.HandleFunc(http.MethodGet+" "+renderhttp.HealthPath, health)
	controlMux.HandleFunc(http.MethodPost+" "+shutdownPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		stopOnce.Do(func() { close(stop) })
	})
	publicMux := http.NewServeMux()
	publicMux.HandleFunc(http.MethodGet+" "+renderhttp.HealthPath, health)
	publicMux.Handle("/", application.Handler)
	publicServer := &http.Server{Handler: publicMux}
	controlServer := &http.Server{Handler: controlMux}
	failures := make(chan error, 2)
	go func() { failures <- publicServer.Serve(listener) }()
	go func() { failures <- controlServer.Serve(control) }()
	if ready != nil {
		if err := json.NewEncoder(ready).Encode(Health{InstanceID: instanceID, Endpoint: endpoint}); err != nil {
			return errors.Join(err, publicServer.Close(), controlServer.Close())
		}
		readySent = true
	}
	slog.Info(fmt.Sprintf("Local service %s is ready at %s with process ID %d", instanceID, endpoint, os.Getpid()))
	// 4. 任一退出来源汇合后停止接收请求，等待已进入的任务完成。
	select {
	case <-ctx.Done():
	case <-stop:
	case err := <-failures:
		if !errors.Is(err, http.ErrServerClosed) {
			returnErr = err
		}
	}
	return errors.Join(returnErr, publicServer.Shutdown(context.Background()), controlServer.Shutdown(context.Background()))
}

func acquire(ctx context.Context, path string, wait bool) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return file, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.Join(err, file.Close())
		}
		if !wait {
			return nil, errors.Join(ErrAlreadyRunning, file.Close())
		}
		if err := pause(ctx); err != nil {
			return nil, errors.Join(err, file.Close())
		}
	}
}

func pause(ctx context.Context) error {
	timer := time.NewTimer(lockPollInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// EndpointRoot 将 AstrBot 常用的 /text2img endpoint 转成通用 API 根地址。
func EndpointRoot(endpoint string) string {
	return strings.TrimSuffix(strings.TrimRight(endpoint, "/"), renderhttp.AstrBotPath)
}
