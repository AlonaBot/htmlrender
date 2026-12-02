# htmlrender 架构

本文维护模块归属、静态依赖和资源生命周期。修改包位置、公开接口或运行状态时同步更新；行为与验证入口见 [开发指南](docs/development.zh-CN.md)。

## 目录与所有者

| 模块 | 职责与状态 | 公开入口及副作用 |
| --- | --- | --- |
| `sdk/htmlrender` | 渲染请求、结果、资源包、Markdown 到 HTML、任务槽与引擎生命周期 | `New`、`Renderer.Render`、`AssetsFromFS`；渲染期间提供临时回环资源服务 |
| `sdk/backend/blitz` | 将渲染参数交给原生桥接 | `New`；持有 Rust Context，输出 RGBA |
| `sdk/backend/chromium` | 浏览器、独立页面与资源加载 | `Factory`、`New`；启动 Chromium，执行页面脚本 |
| `sdk/client` | 远程请求、鉴权与结果解析 | `New`、`Client.Render`；只持有自己的 HTTP 连接池 |
| `sdk/httpapi` | 通用和 AstrBot HTTP 协议 | `New`；按配置持久化 AstrBot 图片引用 |
| `internal/renderhttp` | 渲染 HTTP 路径与自定义响应头的单一协议定义 | 供 HTTP 客户端、Handler 与本机控制引用，无状态与副作用 |
| `internal/blitznative`、`native/blitz-c` | Go/C/Rust ABI、线程本地错误和原生内存归属 | 仅供 Blitz 后端调用；原生内存复制到 Go 后释放 |
| `internal/local` | 实例锁、Unix 控制 socket、服务启动与关闭 | 供 CLI 装配；管理运行目录与服务进程 |
| `cmd/h2i` | 参数、信号、输入输出和依赖装配 | `h2i render/start/serve/status/stop/version` |
| `tests` | 公开入口、真实渲染和测试素材 | 集成测试、卡片资源与生成图片 |

根目录保留工程入口与部署文件，Go 实现全部位于上述目录。类型、校验和生命周期跟随语义所有者；文件按渲染、资源、Markdown 等操作组织。

## 包依赖

`A -> B` 表示 A 的 Go 文件导入 B；这与运行时调用方向分别描述。下面列出当前的跨包依赖，标准库和已声明的第三方依赖由 `go.mod` 管理。

- `sdk/htmlrender`：不导入其他本仓包，通过注入的 `Backend` 调用引擎。
- `sdk/client`、`sdk/httpapi` -> `sdk/htmlrender`、`internal/renderhttp`。
- `sdk/backend/chromium` -> `sdk/htmlrender`。
- `sdk/backend/blitz` -> `sdk/htmlrender`、`internal/blitznative`。
- `internal/local` -> `sdk/htmlrender`、`sdk/client`、`internal/renderhttp`。
- `cmd/h2i` -> `sdk/htmlrender`、`sdk/client`、`sdk/httpapi`、两个 `sdk/backend`、`internal/local`。
- `tests` -> 公开 SDK 和测试素材。`cmd/h2i` 的同包测试可测试参数处理。
- `internal/blitznative`、`internal/renderhttp` 不导入其他本仓 Go 包。

Blitz 后端通过 `internal/blitznative` 调用原生桥接。

## 一次渲染

1. CLI、HTTP Handler 或库调用方提交 `Request`。`sdk/htmlrender` 校验外部输入并生成 `Document`。
2. Renderer 登记活动任务，等待所选引擎的任务槽；首次调用初始化该引擎。
3. 随包资源由本次请求的回环 HTTP 服务提供。后端读取资源、完成布局并返回图像。
4. Renderer 裁剪和编码，返回完整图片、像素尺寸与实际引擎；结束时关闭资源服务并归还任务槽。

本地与 HTTP 路径共用请求和结果含义。`sdk/htmlrender` 无浏览器和 CGO 导入，后端通过 `Config.Engines` 显式装配。AlonaBot 等业务调用方自行管理地址和凭据，通过 `sdk/client` 直连服务；平台 SDK 与平台集成测试由调用方工程维护。

## 状态与兼容性

- Renderer 拥有引擎和活动任务；`Close` 停止接收新任务，等待已进入的任务后关闭后端。Chromium 共用浏览器、每次请求创建页面上下文；Blitz 原生调用结束后释放任务槽。
- Chromium 连接失效后，后续新请求串行重建共享浏览器；正在执行的失败请求保留错误。后端可选的 `Err() error` 使状态快照反映运行故障，健康接口在任一引擎失败时返回 HTTP 503，恢复后返回 200。
- macOS 的 Rust/C 渲染调用持有逐次 autorelease pool，在文档和绘制对象销毁后排空 CoreText 自动释放对象；Go 绑定在同一 OS 线程内完成调用。
- `h2i render` 默认在当前进程内创建 Renderer，完成后关闭；`--endpoint` 显式选择 HTTP 服务。`start`、`serve` 管理常驻服务，使用实例锁与私有 Unix socket；HTTP 客户端关闭只释放自己的连接池。`RuntimeDirectory` 由服务运行端持有。
- 默认本机运行目录继续使用用户缓存中的 `t2i-go/default`，保留已有实例和图片的位置。主库包名为 `htmlrender`，命令名为 `h2i`。
- `/v1/render` 是通用渲染入口；`/text2img/generate` 与 `/text2img/data/` 保留 AstrBot 已有协议含义。
- Docker 将运行状态和图片放在 `/var/lib/htmlrender`。HTML 可以执行脚本和访问渲染账号可访问的资源；服务凭据交给受信调用方，部署边界见[部署指南](docs/deployment.zh-CN.md)。

## 修改与验收

包移动同时更新调用方、构建、CI、文档和 Changelog。公开渲染与生命周期运行 `make test`、`make integration`；容器修改执行 Compose 构建和双引擎请求。具体成功与失败复现见[开发指南](docs/development.zh-CN.md)。
