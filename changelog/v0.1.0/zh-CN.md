## [0.1.0] - 2026-12-01

htmlrender 首次正式发布。你可以在 Go 程序内、通过共享 HTTP 服务或用 `h2i` CLI 把 HTML 与 Markdown 卡片渲染成图片。

### Added

- Go 程序可用 `htmlrender.New` 将 HTML 或 Markdown 渲染为 PNG 或 JPEG，按引擎注册并设置各自的 `Concurrency`。引擎在首次使用时初始化，`Warmup`、`Status` 与 `Close` 管理其生命周期。
- 调用方可在两个引擎间选择：`engine/blitz` 通过 Rust/C 静态库在 CPU 上渲染静态 HTML/CSS；`engine/chromium` 使用 Chrome/Chromium 并支持 JavaScript，并发渲染共享一个浏览器，断开后自动重建。
- 渲染选项支持视口尺寸、设备像素比、仅视口或整页输出、裁剪区域、元素选择器、JPEG 质量、透明背景与资源超时。
- 卡片可用 `AssetsFromFS` 构建请求内的 `Assets` 资源包携带字体、CSS 与图片，也可通过 `BaseURL` 从渲染主机加载相对资源。
- 应用可用 `client` 包调用渲染服务，该包支持 `CGO_ENABLED=0` 构建。
- 服务端可通过 `server` 包的 `http.Handler` 提供 `POST /v1/render` 与 `GET /healthz`，并可启用 Bearer Token 鉴权。引擎故障期间健康检查返回 HTTP 503。
- `h2i` CLI 可在进程内渲染或经 `--endpoint` 调用服务；`start`、`serve`、`status` 与 `stop` 在 macOS 和 Linux 上管理常驻本地服务。
- Dockerfile 与 Docker Compose 配置可运行带 Blitz、Chromium 与中文字体的共享服务。
- 指南涵盖自定义 HTML 与模板、AlonaBot 插件接入、部署和原生构建。

[0.1.0]: https://github.com/AlonaBot/htmlrender/releases/tag/v0.1.0
