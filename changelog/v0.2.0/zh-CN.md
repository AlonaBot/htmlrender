## [0.2.0] - 2026-12-14

### Added

- Go 与 HTTP 调用方可设置 `restricted: true`，在 Chromium 中渲染不可信的 HTML 和 Markdown，禁用页面脚本并拦截全部外部资源，只加载内联 `data:` 图片和字体。受限请求拒绝 `base_url` 与 `assets`，Blitz 拒绝受限请求；Chromium 可用时 `GET /healthz` 的 `capabilities` 包含 `restricted`（[#10](https://github.com/AlonaBot/htmlrender/pull/10)）。
- 可使用发布的 `ghcr.io/alonabot/htmlrender` 镜像在 Linux amd64 或 arm64 上部署：单独下载 `docker-compose.yml` 后运行 `docker compose up -d`。在源码目录中运行 `docker compose up --build` 即可本地构建（[#9](https://github.com/AlonaBot/htmlrender/pull/9)）。
