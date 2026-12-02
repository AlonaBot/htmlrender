package htmlrender

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"
)

const assetListenAddress = "127.0.0.1:0"

// AssetsFromFS 读取可随请求传递的资源，路径相对于 files 的根目录。
// 可传入 embed.FS 的子目录；符号链接和特殊文件返回错误。
func AssetsFromFS(files fs.FS) (map[string][]byte, error) {
	assets := make(map[string][]byte)
	err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("asset %q is not a regular file", name)
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return fmt.Errorf("read asset %q: %w", name, err)
		}
		assets[name] = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	return assets, nil
}

func validateAssets(assets map[string][]byte) error {
	for name := range assets {
		if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
			return &InputError{Cause: fmt.Errorf("asset path %q must be a relative slash-separated file path", name)}
		}
	}
	return nil
}

// serveAssets 为本次渲染保留资源的同源地址；调用方在引擎结束后关闭它。
func serveAssets(assets map[string][]byte) (string, func() error, error) {
	listener, err := net.Listen("tcp", assetListenAddress)
	if err != nil {
		return "", nil, fmt.Errorf("listen for assets: %w", err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		data, ok := assets[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	})}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	close := func() error {
		err := server.Close()
		serveErr := <-done
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
		return errors.Join(err, serveErr)
	}
	return "http://" + listener.Addr().String() + "/", close, nil
}
