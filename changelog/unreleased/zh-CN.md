# 未发布

### Added

- 在 Linux amd64 或 arm64 主机上，单独下载 `docker-compose.yml` 后即可运行 `docker compose up -d`，使用 GHCR 发布镜像部署 htmlrender。
- Go SDK 和 HTTP 请求可通过 `restricted: true` 在 Chromium 中渲染 HTML 和 Markdown，禁用页面脚本和外部资源。`/healthz` 声明 `restricted` 能力，Blitz 明确拒绝受限请求。
