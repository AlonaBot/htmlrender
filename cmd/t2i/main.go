package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/AlonaBot/htmlrender"
	"github.com/AlonaBot/htmlrender/internal/local"
	"github.com/AlonaBot/htmlrender/sdk/backend/blitz"
	"github.com/AlonaBot/htmlrender/sdk/backend/chromium"
	"github.com/AlonaBot/htmlrender/sdk/client"
	"github.com/AlonaBot/htmlrender/sdk/httpapi"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func settings(fs *flag.FlagSet) *local.Config {
	c := &local.Config{}
	fs.StringVar(&c.RuntimeDir, "runtime-dir", "", "共享实例运行目录")
	fs.StringVar(&c.Listen, "listen", "127.0.0.1:8999", "HTTP 监听地址")
	fs.StringVar(&c.DefaultEngine, "default-engine", t2i.Blitz, "服务默认引擎")
	fs.IntVar(&c.Concurrency, "concurrency", 1, "每个引擎的并行任务数")
	fs.StringVar(&c.ChromePath, "chrome", "", "Chrome/Chromium 可执行文件")
	fs.StringVar(&c.DataDir, "data-dir", "", "JSON 模式图片保存目录")
	fs.StringVar(&c.Token, "token", os.Getenv("HTMLRENDER_TOKEN"), "Bearer 凭据，默认读取 HTMLRENDER_TOKEN")
	fs.Lookup("token").DefValue = "" // 帮助文本省略环境变量中的凭据。
	return c
}

func renderer(config local.Config) (*t2i.Renderer, error) {
	return t2i.New(t2i.Config{DefaultEngine: config.DefaultEngine, Engines: map[string]t2i.EngineConfig{
		t2i.Blitz:    {New: blitz.New, Concurrency: config.Concurrency},
		t2i.Chromium: {New: chromium.Factory(config.ChromePath), Concurrency: config.Concurrency},
	}})
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		usage()
		return nil
	}
	if args[0] == "render" {
		return render(ctx, args[1:])
	}
	if args[0] == "version" {
		fmt.Println(local.Version)
		return nil
	}
	if args[0] == "help" || args[0] == "--help" {
		usage()
		return nil
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	config := settings(fs)
	readyFD := fs.Int("ready-fd", 0, "启动助手就绪管道")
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
		defer connection.Close()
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
			defer ready.Close()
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
			dir := config.DataDir
			if dir == "" {
				dir = filepath.Join(resolved.RuntimeDir, "images")
			}
			api, err := httpapi.New(r, httpapi.Config{DataDir: dir, Token: config.Token})
			if err != nil {
				return local.Application{}, errors.Join(err, r.Close())
			}
			return local.Application{Handler: api, Close: r.Close, Status: r.Status}, nil
		}, readyWriter)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func render(ctx context.Context, args []string) (returnErr error) {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	config := settings(fs)
	engine := fs.String("engine", "", "本次渲染引擎：blitz/chromium")
	output := fs.String("output", "output.png", "输出路径，- 表示 stdout")
	fs.StringVar(output, "o", "output.png", "输出路径")
	htmlInput := fs.String("html", "", "直接提供 HTML")
	markdownInput := fs.String("markdown", "", "直接提供 Markdown")
	inputType := fs.String("input-type", "", "html/markdown，默认按文件扩展名判断")
	endpoint := fs.String("endpoint", "", "已有服务 endpoint，设置后直接连接")
	embedded := fs.Bool("embedded", false, "在当前进程内嵌引擎")
	width := fs.Int("width", 800, "viewport 宽度")
	height := fs.Int("height", 720, "viewport 高度")
	dpr := fs.Float64("dpr", 1, "device pixel ratio")
	fullPage := fs.Bool("full-page", true, "整页输出")
	transparent := fs.Bool("transparent", false, "透明 PNG 背景")
	format := fs.String("format", "", "png/jpeg，默认按输出扩展名判断")
	quality := fs.Int("quality", 90, "JPEG 质量")
	clip := fs.String("clip", "", "CSS 像素 x,y,width,height")
	selector := fs.String("selector", "", "截取第一个匹配元素，与 clip 互斥")
	assetsDir := fs.String("assets-dir", "", "随请求传递的资源目录，与 base-url 互斥")
	baseURL := fs.String("base-url", "", "资源基地址，文件输入默认使用所在目录")
	resourceTimeout := fs.Int("resource-timeout-ms", 10000, "子资源加载超时")
	if err := parseInterspersed(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return errors.New("render accepts one input file or stdin (-)")
	}
	request := t2i.Request{HTML: *htmlInput, Markdown: *markdownInput, Engine: *engine, BaseURL: *baseURL, Options: t2i.Options{Width: *width, Height: *height, DPR: *dpr, FullPage: fullPage, Format: *format, Quality: *quality, OmitBackground: *transparent, ResourceTimeoutMS: *resourceTimeout, Selector: *selector}}
	if *assetsDir != "" {
		var err error
		request.Assets, err = t2i.AssetsFromFS(os.DirFS(*assetsDir))
		if err != nil {
			return err
		}
		if request.BaseURL != "" {
			return errors.New("choose assets-dir or base-url")
		}
	}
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
		kind := *inputType
		if kind == "" {
			kind = "html"
			if strings.EqualFold(filepath.Ext(input), ".md") {
				kind = "markdown"
			}
		}
		switch kind {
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
		request.Options.Format = "png"
		if ext := strings.ToLower(filepath.Ext(*output)); ext == ".jpg" || ext == ".jpeg" {
			request.Options.Format = "jpeg"
		}
	}
	if *clip != "" {
		parts := strings.Split(*clip, ",")
		if len(parts) != 4 {
			return errors.New("clip requires x,y,width,height")
		}
		values := make([]float64, 4)
		for i, part := range parts {
			value, err := strconv.ParseFloat(part, 64)
			if err != nil {
				return err
			}
			values[i] = value
		}
		request.Options.Clip = &t2i.Rect{X: values[0], Y: values[1], Width: values[2], Height: values[3]}
	}
	if *embedded && *endpoint != "" {
		return errors.New("choose embedded or endpoint")
	}
	var caller interface {
		Render(context.Context, t2i.Request) (t2i.Result, error)
		Close() error
	}
	if *embedded {
		resolved, err := config.Defaults()
		if err != nil {
			return err
		}
		r, err := renderer(resolved)
		if err != nil {
			return err
		}
		caller = r
	} else {
		var c *client.Client
		var err error
		if *endpoint != "" {
			c, err = client.New(client.Config{Endpoint: local.EndpointRoot(*endpoint), Token: config.Token})
		} else {
			config.Binary, err = os.Executable()
			if err == nil {
				c, err = local.EnsureLocal(ctx, *config)
			}
		}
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
	if *output == "-" {
		_, err = os.Stdout.Write(result.Data)
	} else {
		err = os.WriteFile(*output, result.Data, 0644)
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
	fmt.Println("t2i render <file|-> [--engine blitz|chromium] [-o image.png]\nt2i start | serve | status | stop [--runtime-dir DIR]\nt2i version\n\nrender 默认复用本地共享服务；--embedded 使用库模式，--endpoint 连接指定服务。")
}
