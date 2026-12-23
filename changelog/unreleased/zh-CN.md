# 未发布

### Fixed

- 修复了页面图标缺失时 Chromium 偶发报错 `HTTP 404 for ` 且 URL 为空的问题。
- `h2i serve` 与官方镜像的 `GET /healthz` 现在返回 `capabilities`。此前缺少该字段，Core 会把渲染服务判为不支持受限渲染。
