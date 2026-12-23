# 未发布

### Fixed

- `h2i serve` 与官方镜像的 `GET /healthz` 现在返回 `capabilities`。此前缺少该字段，Core 会把渲染服务判为不支持受限渲染。
