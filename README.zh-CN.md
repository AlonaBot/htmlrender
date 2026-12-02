# htmlrender

将 HTML 或 Markdown 卡片渲染为图片，提供本地 Go 库、独立 HTTP 服务和轻量客户端，同时支持 **Blitz** 与 **Chromium**。

[English](README.md) · [AlonaBot 接入](docs/alonabot.zh-CN.md) · [原生构建](native/README.zh-CN.md)

| 使用方式 | 入口 |
| --- | --- |
| 小服务器或多个 Bot 共享渲染端 | `sdk/client` 连接自行部署的服务 |
| Go 应用进程内渲染 | `htmlrender.New` 登记所需后端 |
| 命令行与长期驻留服务 | `cmd/h2i` |
| AlonaBot 插件调用渲染服务 | `sdk/client`，地址与凭据由业务插件配置 |

主库包名为 `htmlrender`，导入路径为 `github.com/AlonaBot/htmlrender/sdk/htmlrender`；module 路径为 `github.com/AlonaBot/htmlrender`，命令名为 `h2i`。

公开扩展包统一放在 `sdk`，CLI 进程管理和原生绑定放在 `internal`，集成测试与素材放在 `tests`。所有 Go 包共用根目录的 `go.mod`。公开导入路径统一为 `github.com/AlonaBot/htmlrender/sdk/...`，根目录保留工程入口与部署文件。

部署共享服务可直接使用 [Docker 与 Compose](docs/deployment.zh-CN.md)；参与仓库开发见[开发指南](docs/development.zh-CN.md)、[贡献指南](CONTRIBUTING.zh-CN.md)和 [Changelog](CHANGELOG.md)。

## 调用远程服务

```fish
go get github.com/AlonaBot/htmlrender/sdk/htmlrender@main
```

```go
import (
    "github.com/AlonaBot/htmlrender/sdk/htmlrender"
    "github.com/AlonaBot/htmlrender/sdk/client"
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
    Options: htmlrender.Options{Width: 800, Selector: "#card"},
})
// result.ImageBytes 为图片字节，Width/Height 为物理像素尺寸。
```

客户端支持 `CGO_ENABLED=0` 构建；Chrome 和 Blitz 原生库由渲染端持有。字体、CSS 和图片通过下文的 `Assets` 随请求发送。

## 在 Go 应用中渲染

```go
import (
    "github.com/AlonaBot/htmlrender/sdk/htmlrender"
    "github.com/AlonaBot/htmlrender/sdk/backend/chromium"
)

renderer, err := htmlrender.New(htmlrender.Config{
    DefaultEngine: htmlrender.Chromium,
    Engines: map[string]htmlrender.EngineConfig{
        htmlrender.Chromium: {New: chromium.Factory(""), Concurrency: 2},
    },
})
if err != nil {
    return err
}
defer renderer.Close()

result, err := renderer.Render(ctx, htmlrender.Request{Markdown: "# 来自 Go 的卡片"})
```

宿主持有并共享 Renderer。Chromium 的任务槽共用浏览器，每个请求使用独立 BrowserContext；Blitz 每槽持有独立原生 Context。引擎首次使用时初始化，也可调用 `Warmup(engine)` 提前准备。`Close` 等待已进入的任务结束后关闭后端。

使用 Blitz 时导入 `github.com/AlonaBot/htmlrender/sdk/backend/blitz`，登记 `htmlrender.Blitz: {New: blitz.New}`，按[原生链接说明](native/README.zh-CN.md)构建。默认引擎为空时选 Blitz，请求省略引擎时沿用运行端配置；失败保留完整原因。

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
    Options: htmlrender.Options{Selector: "#card", OmitBackground: true},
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

```fish
set -x HTMLRENDER_TOKEN '自行管理的访问凭据'
./bin/h2i serve --listen 127.0.0.1:8999 \
    --runtime-dir /var/lib/htmlrender/runtime \
    --data-dir /var/lib/htmlrender/images
```

在回环监听前配置 HTTPS 反向代理，或通过私网访问，客户端填写相应地址与凭据。空凭据延续现有本地免鉴权流程。

渲染端以专用用户运行在隔离的容器或虚拟机中，只挂载所需字体与数据，并按部署场景控制网络访问。接受的 HTML 可以在 Chromium 中执行脚本，并读取该运行账号可访问的资源。服务凭据交给可信调用方。

| HTTP 路由 | 行为 |
| --- | --- |
| `POST /v1/render` | JSON 请求，返回图片及 `X-Image-Width`、`X-Image-Height`、`X-Render-Engine`、`X-Render-Duration` |
| `POST /text2img/generate` | AstrBot 风格入口，默认返回图片；`json=true` 返回持久化引用 |
| `GET /text2img/data/<id>.png` | 读取持久化图片，也支持 `.jpeg` |
| `GET /healthz` | 引擎和运行状态，省略凭据 |

配置凭据后，渲染与取图均需 `Authorization: Bearer <token>`，健康检查继续公开。AstrBot 引用保持 `{"code":0,"message":"success","data":{"id":"data/<id>.png"}}`；图片保留至显式清理。错误保留完整内容。

应用内使用 HTTP Handler 时，直接返回图片可省略 `httpapi.Config.ImageDirectory`；AstrBot `json=true` 需要指定目录，首次使用时创建。

排队任务响应 context 取消；Chromium 取消当前 BrowserContext。已进入 Blitz 原生调用的任务在调用返回后释放槽并报告取消。客户端关闭时释放自己的空闲连接，共享服务继续运行。

## 本地资源样本

2026-11-29，macOS arm64，Release 构建，640×460 资料卡、DPR 1，经回环 HTTP 调用。启动时间包含引擎预热；热渲染为后续五次请求的墙钟时间中位数，RSS 为这些请求完成后的服务及全部子进程合计。

| Engine | Startup (ms) | First HTTP render (ms) | Warm HTTP median (ms) | Idle tree RSS (MiB) |
| --- | ---: | ---: | ---: | ---: |
| blitz | 1736.1 | 73.2 | 26.8 | 55.2 |
| chromium | 587.2 | 266.9 | 183.9 | 873.1 |

2026-11-30 修复 macOS 原生自动释放对象积累后，同一资料卡经 Blitz HTTP 连续渲染 1100 次，客户端并发 4、引擎并发 1；第 100 次和第 1100 次的服务 RSS 分别为 57.9、60.2 MiB。该样本覆盖随包字体、CSS 和图片。

## 验证

```fish
make test
make integration
```

`make integration` 通过真实素材验证本地／HTTP × Blitz／Chromium，并启用 race 检查。该命令需要 Chrome。CI 在 Linux amd64 执行并上传渲染图片；本地开发平台为 macOS arm64。平台专用的插件集成测试由业务插件仓库维护。

项目代码采用 [MIT](LICENSE)，原生来源与示例字体保留各自许可，详见[第三方说明](THIRD_PARTY_NOTICES.md)。
