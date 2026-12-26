## [0.2.1] - 2026-12-24

### Fixed

- `h2i serve` 与官方镜像的 `GET /healthz` 现在返回 `capabilities`。此前缺少该字段，Core 会把渲染服务判为不支持受限渲染（[#13](https://github.com/AlonaBot/htmlrender/pull/13)）。
- 修复了页面图标缺失时 Chromium 偶发报错 `HTTP 404 for ` 且 URL 为空的问题（[#14](https://github.com/AlonaBot/htmlrender/pull/14)）。

### Security

- 官方镜像改用 Go 1.27.5 构建，包含上游对标准库的安全修复。
