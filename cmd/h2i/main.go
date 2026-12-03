// h2i 命令装配渲染库、HTTP 服务与本机实例控制。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/AlonaBot/htmlrender"
	"github.com/AlonaBot/htmlrender/client"
	"github.com/AlonaBot/htmlrender/engine/blitz"
	"github.com/AlonaBot/htmlrender/engine/chromium"
	"github.com/AlonaBot/htmlrender/internal/local"
	"github.com/AlonaBot/htmlrender/server"
)

const (
	exitFailure         = 1
	defaultOutputPath   = "output.png"
	clipCoordinateCount = 4
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitFailure)
	}
}

func settings(fs *flag.FlagSet) *local.Config {
	c := &local.Config{}
	fs.StringVar(&c.RuntimeDirectory, "runtime-dir", "", "shared instance runtime directory")
	fs.StringVar(&c.Listen, "listen", local.DefaultListenAddress, "HTTP listen address")
	fs.StringVar((*string)(&c.DefaultEngine), "default-engine", string(htmlrender.Blitz), "default rendering engine")
	fs.IntVar(&c.Concurrency, "concurrency", 1, "parallel tasks per engine")
	fs.StringVar(&c.ChromiumExecutable, "chrome", "", "Chrome/Chromium executable")
	fs.StringVar(&c.Token, "token", os.Getenv(local.TokenEnvironment), "Bearer token, defaults to HTMLRENDER_TOKEN")
	fs.Lookup("token").DefValue = "" // 帮助文本省略环境变量中的凭据。
	return c
}

func renderer(config local.Config) (*htmlrender.Renderer, error) {
	return htmlrender.New(htmlrender.Config{DefaultEngine: config.DefaultEngine, Engines: map[htmlrender.EngineName]htmlrender.EngineConfig{
		htmlrender.Blitz:    {New: blitz.New(), Concurrency: config.Concurrency},
		htmlrender.Chromium: {New: chromium.New(config.ChromiumExecutable), Concurrency: config.Concurrency},
	}})
}

func run(ctx context.Context, args []string) (returnErr error) {
	if len(args) == 0 {
		usage()
		return nil
	}
	if args[0] == "render" {
		return render(ctx, args[1:])
	}
	if args[0] == "version" {
		fmt.Println(htmlrender.Version)
		return nil
	}
	if args[0] == "help" || args[0] == "--help" {
		usage()
		return nil
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	config := settings(fs)
	readyFD := fs.Int("ready-fd", 0, "startup readiness pipe descriptor")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected positional argument")
	}
	switch args[0] {
	case "start":
		binary, err := os.Executable()
		if err != nil {
			return err
		}
		config.Binary = binary
		connection, err := local.EnsureLocal(ctx, *config)
		if err != nil {
			return err
		}
		defer func() { returnErr = errors.Join(returnErr, connection.Close()) }()
		status, err := local.Status(ctx, *config)
		if err != nil {
			return err
		}
		return printJSON(status)
	case "status":
		status, err := local.Status(ctx, *config)
		if err != nil {
			return err
		}
		return printJSON(status)
	case "stop":
		return local.Stop(ctx, *config)
	case "serve":
		var ready *os.File
		if *readyFD != 0 {
			ready = os.NewFile(uintptr(*readyFD), "ready")
			defer func() { returnErr = errors.Join(returnErr, ready.Close()) }()
		}
		var readyWriter io.Writer
		if ready != nil {
			readyWriter = ready
		}
		return local.Run(ctx, *config, func() (local.Application, error) {
			resolved, err := config.Defaults()
			if err != nil {
				return local.Application{}, err
			}
			r, err := renderer(resolved)
			if err != nil {
				return local.Application{}, err
			}
			if err := r.Warmup(""); err != nil {
				return local.Application{}, errors.Join(err, r.Close())
			}
			handler := server.New(r, server.Config{Token: config.Token})
			return local.Application{Handler: handler, Close: r.Close, Status: r.Status}, nil
		}, readyWriter)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func render(ctx context.Context, args []string) (returnErr error) {
	// 1. 解析输入、资源与截图参数，所有路径共享同一渲染请求。
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	config := settings(fs)
	engine := fs.String("engine", "", "rendering engine: blitz/chromium")
	output := fs.String("output", defaultOutputPath, "output path, - for stdout")
	fs.StringVar(output, "o", defaultOutputPath, "output path")
	htmlInput := fs.String("html", "", "inline HTML document")
	markdownInput := fs.String("markdown", "", "inline Markdown document")
	inputType := fs.String("input-type", "", "html/markdown, inferred from the file extension by default")
	endpoint := fs.String("endpoint", "", "existing rendering service endpoint")
	width := fs.Int("width", htmlrender.DefaultViewportWidth, "viewport width in CSS pixels")
	height := fs.Int("height", htmlrender.DefaultViewportHeight, "viewport height in CSS pixels")
	dpr := fs.Float64("dpr", 1, "device pixel ratio")
	fullPage := fs.Bool("full-page", true, "capture the full page")
	transparent := fs.Bool("transparent", false, "transparent PNG background")
	format := fs.String("format", "", "png/jpeg, inferred from the output extension by default")
	quality := fs.Int("quality", htmlrender.DefaultJPEGQuality, "JPEG quality")
	clip := fs.String("clip", "", "clip x,y,width,height in CSS pixels")
	selector := fs.String("selector", "", "capture the first matching element, exclusive with clip")
	assetsDir := fs.String("assets-dir", "", "bundled resource directory, exclusive with base-url")
	baseURL := fs.String("base-url", "", "resource base URL, defaults to the input file directory")
	resourceTimeout := fs.Int64("resource-timeout-ms", htmlrender.DefaultResourceTimeout.Milliseconds(), "resource load timeout in milliseconds")
	if err := parseInterspersed(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return errors.New("render accepts one input file or stdin (-)")
	}
	// 超出 Duration 范围的毫秒数会在换算时溢出，先按引擎期限上限拒绝。
	if *resourceTimeout < 1 || *resourceTimeout > math.MaxUint32 {
		return errors.New("resource-timeout-ms must fit a positive uint32")
	}
	request := htmlrender.Request{HTML: *htmlInput, Markdown: *markdownInput, Engine: htmlrender.EngineName(*engine), BaseURL: *baseURL, Options: htmlrender.Options{ViewportWidth: *width, ViewportHeight: *height, DeviceScaleFactor: *dpr, ViewportOnly: !*fullPage, Format: htmlrender.Format(*format), JPEGQuality: *quality, Transparent: *transparent, ResourceTimeout: time.Duration(*resourceTimeout) * time.Millisecond, Selector: *selector}}
	if *assetsDir != "" {
		var err error
		request.Assets, err = htmlrender.AssetsFromFS(os.DirFS(*assetsDir))
		if err != nil {
			return err
		}
		if request.BaseURL != "" {
			return errors.New("choose assets-dir or base-url")
		}
	}

	// 2. 读取文档并按输入文件位置解析相对资源。
	if fs.NArg() == 1 {
		if request.HTML != "" || request.Markdown != "" {
			return errors.New("choose a file or inline content")
		}
		input := fs.Arg(0)
		var data []byte
		var err error
		if input == "-" {
			data, err = io.ReadAll(os.Stdin)
		} else {
			data, err = os.ReadFile(input)
		}
		if err != nil {
			return err
		}
		inputFormat := *inputType
		if inputFormat == "" {
			inputFormat = "html"
			if strings.EqualFold(filepath.Ext(input), ".md") {
				inputFormat = "markdown"
			}
		}
		switch inputFormat {
		case "html":
			request.HTML = string(data)
		case "markdown":
			request.Markdown = string(data)
		default:
			return errors.New("input-type must be html or markdown")
		}
		if request.BaseURL == "" && input != "-" && *assetsDir == "" {
			absolute, err := filepath.Abs(input)
			if err != nil {
				return err
			}
			request.BaseURL = (&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Dir(absolute)) + "/"}).String()
		}
	}
	if request.Options.Format == "" {
		request.Options.Format = htmlrender.PNG
		if ext := strings.ToLower(filepath.Ext(*output)); ext == ".jpg" || ext == ".jpeg" {
			request.Options.Format = htmlrender.JPEG
		}
	}
	if *clip != "" {
		parts := strings.Split(*clip, ",")
		if len(parts) != clipCoordinateCount {
			return errors.New("clip requires x,y,width,height")
		}
		values := make([]float64, clipCoordinateCount)
		for i, part := range parts {
			value, err := strconv.ParseFloat(part, 64)
			if err != nil {
				return err
			}
			values[i] = value
		}
		request.Options.Clip = &htmlrender.Rect{X: values[0], Y: values[1], Width: values[2], Height: values[3]}
	}

	// 3. 选择本地引擎或远程客户端，统一释放本次调用方资源。
	var caller interface {
		Render(context.Context, htmlrender.Request) (htmlrender.Result, error)
		Close() error
	}
	if *endpoint == "" {
		r, err := renderer(*config)
		if err != nil {
			return err
		}
		caller = r
	} else {
		c, err := client.New(client.Config{Endpoint: *endpoint, Token: config.Token})
		if err != nil {
			return err
		}
		caller = c
	}
	defer func() { returnErr = errors.Join(returnErr, caller.Close()) }()
	result, err := caller.Render(ctx, request)
	if err != nil {
		return err
	}

	// 4. 输出真实图片及本次渲染元数据。
	if *output == "-" {
		_, err = os.Stdout.Write(result.ImageBytes)
	} else {
		err = os.WriteFile(*output, result.ImageBytes, 0644)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%s: %dx%d %s, %s -> %s\n", result.Engine, result.Width, result.Height, result.MediaType, result.Duration, *output)
	return nil
}

// 标准库 FlagSet 默认在第一个文件名处停止；这里支持 render file --engine blitz。
func parseInterspersed(fs *flag.FlagSet, args []string) error {
	var options, positionals []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			positionals = append(positionals, arg)
			continue
		}
		options = append(options, arg)
		name, _, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		f := fs.Lookup(name)
		if f == nil || hasValue {
			continue
		}
		if boolean, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && boolean.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			i++
			options = append(options, args[i])
		}
	}
	return fs.Parse(append(options, positionals...))
}

func printJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func usage() {
	fmt.Println("h2i render <file|-> [--engine blitz|chromium] [-o image.png]\nh2i start | serve | status | stop [--runtime-dir DIR]\nh2i version\n\nrender runs in process by default; --endpoint connects to a service.")
}
