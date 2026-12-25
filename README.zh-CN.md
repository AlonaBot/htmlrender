[English](README.md) · 简体中文

<h1 align="center">htmlrender</h1>

<p align="center">
  <a href="https://github.com/AlonaBot/htmlrender/actions/workflows/ci.yml"><img src="https://github.com/AlonaBot/htmlrender/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue?style=flat-square" alt="MIT"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.27.3-00ADD8?style=flat-square&amp;logo=go&amp;logoColor=white" alt="Go 1.27.3"></a>
  <a href="https://github.com/AlonaBot/htmlrender/releases/latest"><img src="https://img.shields.io/github/v/release/AlonaBot/htmlrender?style=flat-square&amp;color=22B8CF" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/AlonaBot/htmlrender"><img src="https://img.shields.io/badge/Go-Reference-00ADD8?style=flat-square" alt="Go Reference"></a>
</p>

<p align="center">在 Go 中把 HTML 与 Markdown 卡片渲染为图片。<br>可进程内渲染、部署共享 HTTP 服务，或用轻量客户端调用。</p>

<p align="center">
  <a href="docs/templates.zh-CN.md">模板</a> ·
  <a href="docs/alonabot.zh-CN.md">AlonaBot 接入</a> ·
  <a href="docs/deployment.zh-CN.md">部署</a> ·
  <a href="native/README.zh-CN.md">原生构建</a> ·
  <a href="changelog/README.zh-CN.md">更新日志</a> ·
  <a href="CONTRIBUTING.zh-CN.md">贡献指南</a> ·
  <a href="https://github.com/AlonaBot/htmlrender/issues/new">反馈问题</a>
</p>

## 核心特性

- **双引擎**：**Blitz** 在 CPU 上渲染静态 HTML/CSS，内存占用小；**Chromium** 运行完整浏览器并支持 JavaScript。每个请求可单独选择。
- **三种调用方式**：用 `htmlrender.New` 在进程内渲染；由 `h2i serve` 或 Docker Compose 提供 `POST /v1/render`；或通过支持 `CGO_ENABLED=0` 构建的 `client` 调用服务。
- **卡片自带素材**：字体、CSS 与图片作为 `Assets` 随请求发送，相对路径保持原有含义。
- **精确输出**：按 Selector 或裁剪区域截取，选择仅视口或整页输出，按 DPR 缩放，输出支持透明背景的 PNG 或 JPEG。
- **共享渲染端**：按引擎设置并发、首次使用时初始化，配合健康检查与 Chromium 自动恢复，多个 Bot 可共用同一渲染端。

## 选择入口

| 使用方式 | 入口 |
| --- | --- |
| 小服务器或多个 Bot 共享渲染端 | `client` 连接自行部署的服务 |
| Go 应用进程内渲染 | `htmlrender.New` 登记所需引擎 |
| 命令行与长期驻留服务 | `cmd/h2i` |
| AlonaBot 插件调用渲染服务 | `client`，地址与凭据由业务插件配置 |

主库包 `htmlrender` 位于 module 根，导入路径为 `github.com/AlonaBot/htmlrender`；命令名为 `h2i`。

公开包为根包、`client`、`server`、`engine/blitz` 与 `engine/chromium`。CLI 进程管理和原生绑定放在 `internal`，集成测试与素材放在 `tests`。所有 Go 包共用根目录的 `go.mod`。

## 调用远程服务

```fish
go get github.com/AlonaBot/htmlrender@latest
```

```go
import (
    "github.com/AlonaBot/htmlrender"
    "github.com/AlonaBot/htmlrender/client"
)

c, err := client.New(client.Config{
    Endpoint: "https://render.example.com",
    Token:    token,
})
if err != nil {
    return err
}
defer c.Close()

result, err := c.Render(ctx, htmlrender.Request{
    HTML: `<article id="card" style="width:600px;padding:24px"><h1>你好，世界</h1></article>`,
    Engine: htmlrender.Chromium,
    Options: htmlrender.Options{ViewportWidth: 800, Selector: "#card"},
})
// result.ImageBytes 为图片字节，Width/Height 为物理像素尺寸。
```

客户端支持 `CGO_ENABLED=0` 构建；Chrome 和 Blitz 原生库由渲染端持有。字体、CSS 和图片通过下文的 `Assets` 随请求发送。

## 在 Go 应用中渲染

```go
import (
    "github.com/AlonaBot/htmlrender"
    "github.com/AlonaBot/htmlrender/engine/chromium"
)

renderer, err := htmlrender.New(htmlrender.Config{
    DefaultEngine: htmlrender.Chromium,
    Engines: map[htmlrender.EngineName]htmlrender.EngineConfig{
        htmlrender.Chromium: {New: chromium.New(""), Concurrency: 2},
    },
})
if err != nil {
    return err
}
defer renderer.Close()

result, err := renderer.Render(ctx, htmlrender.Request{Markdown: "# 来自 Go 的卡片"})
```

宿主持有并共享 Renderer。`Concurrency` 指定每个引擎可并行的渲染数：Chromium 的并发实例共用浏览器，每个请求使用独立 BrowserContext；Blitz 每个并发实例持有独立原生 Context。引擎首次使用时初始化，也可调用 `Warmup(engine)` 提前准备。`Close` 等待已进入的任务结束后关闭已初始化的引擎。

使用 Blitz 时导入 `github.com/AlonaBot/htmlrender/engine/blitz`，登记 `htmlrender.Blitz: {New: blitz.New()}`，按[原生链接说明](native/README.zh-CN.md)构建。默认引擎为空时选 Blitz，请求省略引擎时沿用运行端配置；失败保留完整原因。

## 随卡片传递字体与图片

```go
assets, err := htmlrender.AssetsFromFS(os.DirFS("assets"))
if err != nil {
    return err
}
result, err := c.Render(ctx, htmlrender.Request{
    HTML: `<link rel="stylesheet" href="styles/card.css"><article id="card">你好</article>`,
    Assets: assets,
    Engine: htmlrender.Chromium,
    Options: htmlrender.Options{Selector: "#card", Transparent: true},
})
```

`Assets` 是相对路径到文件字节的映射，路径使用 `/` 分隔。`AssetsFromFS` 支持 `embed.FS` 和 `fs.Sub`，遇到符号链接或特殊文件会返回错误。CSS 中的 `../fonts/Roboto.ttf` 等引用保留目录含义。每次渲染通过临时回环 HTTP 地址提供素材，结束后释放；JSON 将字节编码为 base64。

`Assets` 与 `BaseURL` 选择一种。`BaseURL` 保留原有含义：由**渲染运行端**从该基地址加载相对资源。完整 HTTP(S) 资源地址继续可用，`file://` 读取渲染端文件。资源获取失败时返回具体地址和原因；Blitz 沿用上游解码行为，损坏的图片可能被略过并返回渲染结果，Chromium 会返回图片解码错误。

在调用方执行模板，再把生成的 HTML 传给 `Request.HTML`。标准库 `html/template`、随包资源及本地／HTTP 调用见[自定义 HTML 与模板](docs/templates.zh-CN.md)。HTML 与 Markdown 选择一种。

## 构建与命令行

工具链使用 Go 1.27.3、Rust 1.91+ 和 C 编译器，渲染端需有 Chrome/Chromium。Linux 还需 Fontconfig 开发文件；中文卡片需安装中文字体，例如 Debian/Ubuntu 的 `libfontconfig1-dev`、`fonts-noto-cjk`。

```fish
asdf install
make build
./bin/h2i render tests/testdata/card/card.html \
    --assets-dir tests/testdata/card --selector '#card' \
    --engine blitz --transparent -o card.png
./bin/h2i render tests/testdata/card/card.html \
    --assets-dir tests/testdata/card --selector '#card' \
    --engine chromium --endpoint https://render.example.com -o remote.png
```

`render` 默认在当前进程内渲染，写出图片后退出。指定 `--endpoint` 时调用 HTTP 服务，凭据通过 `HTMLRENDER_TOKEN` 或 `--token` 提供。需要常驻服务时显式执行 `start` 或 `serve`，渲染时通过 `--endpoint` 指定其地址。

```fish
./bin/h2i start --concurrency 2
./bin/h2i status
./bin/h2i stop
```

常驻服务按同一系统用户、同一运行目录共用一个实例，启动设置保持至实例停止。默认目录为用户缓存目录下的 `t2i-go/default`，日志位于其中的 `service.log`。macOS/Linux 的控制命令通过私有 Unix socket 操作实例，`stop` 等待活动任务结束。

渲染参数还包括 `--width`、`--height`、`--dpr`、`--clip x,y,width,height`、`--full-page=false`、`--format jpeg`、`--quality`、`--base-url` 与 `--resource-timeout-ms`。Selector 截取第一个匹配元素，与 Clip 互斥；省略时沿用原有整页或 viewport 行为，整页至少保留 viewport 高度，默认 viewport 为 800×720。DPR 决定输出缩放；PNG 支持透明背景，JPEG 合成白底。

## 部署共享服务

无需本地构建，单独下载 Compose 文件即可[部署 GHCR 发布镜像](docs/deployment.zh-CN.md#使用发布镜像)。

```fish
set -x HTMLRENDER_TOKEN '自行管理的访问凭据'
./bin/h2i serve --listen 127.0.0.1:8999 \
    --runtime-dir /var/lib/htmlrender/runtime
```

在回环监听前配置 HTTPS 反向代理，或通过私网访问，客户端填写相应地址与凭据。空凭据延续现有本地免鉴权流程。

渲染端以专用用户运行在隔离的容器或虚拟机中，只挂载所需字体与数据，并按部署场景控制网络访问。接受的 HTML 可以在 Chromium 中执行脚本，并读取该运行账号可访问的资源。服务凭据交给可信调用方。

| HTTP 路由 | 行为 |
| --- | --- |
| `POST /v1/render` | JSON 请求，返回图片及 `X-Render-Width`、`X-Render-Height`、`X-Render-Engine`、`X-Render-Duration` |
| `GET /healthz` | 引擎和运行状态，省略凭据 |

请求正文是 `htmlrender.Request` 的 JSON 形式；选项字段为 Go 字段名的 snake case，例如 `viewport_width`、`viewport_only`、`format`、`jpeg_quality` 和 `transparent`，`resource_timeout_ms` 以整毫秒传递 `ResourceTimeout`。未知字段会被拒绝。

配置凭据后，渲染需 `Authorization: Bearer <token>`，健康检查继续公开。失败返回 `{"error":"<完整原因>"}`，调用方可修正的输入错误为 HTTP 400，其余为 500。

在其他服务中嵌入 HTTP 接口时使用 `server.New(renderer, server.Config{Token: token})`，它返回 `http.Handler`。

排队任务响应 context 取消；Chromium 取消当前 BrowserContext。已进入 Blitz 原生调用的任务在调用返回后归还引擎实例并报告取消。客户端关闭时释放自己的空闲连接，共享服务继续运行。

### 受限渲染

处理模型内容时，先确认 `GET /healthz` 返回 HTTP 200 且 `capabilities` 包含 `restricted`，再向 `POST /v1/render` 发送：

```json
{"engine":"chromium","restricted":true,"markdown":"# 今日摘要"}
```

Go SDK 使用 `htmlrender.Request{Engine: htmlrender.Chromium, Restricted: true, Markdown: "# 今日摘要"}`。也可将 `markdown` 换成 `html`，直接提交含 CSS 和 SVG 的页面。Markdown 转换后保留的原始 HTML 遵循同一策略。

Chromium 禁用页面脚本、事件处理属性和 `javascript:` URL。允许内联样式及 `data:` 图片和字体；其余资源请求全部拦截，包括本地文件、外部样式表、CSS 引用、子框架和嵌套 SVG 的外部引用。非空 `base_url`、非空 `assets` 或选择 Blitz（含默认选择）会返回 `InputError`（HTTP 400）。省略 `restricted` 或设为 `false` 沿用普通渲染行为。

## 资源占用

2026-11-29，macOS arm64，Release 构建，640×460 资料卡、DPR 1，经回环 HTTP 调用。启动时间包含引擎预热；热渲染为后续五次请求的墙钟时间中位数，RSS 为这些请求完成后的服务及全部子进程合计。

| Engine | Startup (ms) | First HTTP render (ms) | Warm HTTP median (ms) | Idle tree RSS (MiB) |
| --- | ---: | ---: | ---: | ---: |
| blitz | 1736.1 | 73.2 | 26.8 | 55.2 |
| chromium | 587.2 | 266.9 | 183.9 | 873.1 |

2026-11-30 修复 macOS 原生自动释放对象积累后，同一资料卡经 Blitz HTTP 连续渲染 1100 次，客户端并发 4、引擎并发 1；第 100 次和第 1100 次的服务 RSS 分别为 57.9、60.2 MiB。该样本覆盖随包字体、CSS 和图片。

## 文档与贡献

| 你想做什么 | 从这里开始 |
| --- | --- |
| 渲染自定义 HTML 或 Go 模板 | [自定义 HTML 与模板](docs/templates.zh-CN.md) |
| 在 AlonaBot 插件中调用渲染端 | [AlonaBot 接入](docs/alonabot.zh-CN.md) |
| 用 Docker 运行共享服务 | [Docker 与 Compose](docs/deployment.zh-CN.md) |
| 构建并链接 Blitz 原生库 | [原生构建](native/README.zh-CN.md) |
| 修改代码或运行检查 | [开发指南](docs/development.zh-CN.md) · [架构](ARCHITECTURE.md) · [编码规范](docs/coding-standards.zh-CN.md) |
| 反馈问题或提交改动 | [贡献指南](CONTRIBUTING.zh-CN.md) |
| 查看版本变化 | [更新日志](changelog/README.zh-CN.md) |

```fish
make test
make integration
```

`make integration` 通过真实素材验证本地／HTTP × Blitz／Chromium，并启用 race 检查。该命令需要 Chrome。发布流程和手动触发的 CI 在 Linux amd64 执行并上传渲染图片；本地开发平台为 macOS arm64。平台专用的插件集成测试由业务插件仓库维护。

## 许可

项目代码采用 [MIT 许可](LICENSE)，原生来源与示例字体保留各自许可，详见[第三方说明](THIRD_PARTY_NOTICES.md)。
