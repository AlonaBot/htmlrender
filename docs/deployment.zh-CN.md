# 部署 htmlrender

[English](deployment.md)

本文维护 Docker、Compose、状态归属与运行边界。修改镜像、运行参数、存储或健康检查时同步更新，并执行开发指南中的容器检查。

## 使用发布镜像

在空目录中单独下载 Compose 文件，在同目录新建 `.env`，写入 `HTMLRENDER_TOKEN=自行管理的访问凭据`。Compose 会按主机架构选择 Linux amd64 或 arm64 镜像。

```fish
curl -fLO https://raw.githubusercontent.com/AlonaBot/htmlrender/main/docker-compose.yml
docker compose pull
docker compose up -d
```

单独拉取镜像可运行 `docker pull ghcr.io/alonabot/htmlrender:latest`。如需固定版本，将 `image:` 中的 `latest` 替换为已发布版本号，去掉 Git 标签的 `v` 前缀（`vX.Y.Z` → `X.Y.Z`）。升级时重新拉取并执行 `docker compose up -d`。

## 用 Compose 本地构建

在源码根目录执行：

```fish
cp .env.example .env
# 在 .env 中填写自行管理的 HTMLRENDER_TOKEN。
docker compose up --build --wait
curl --fail http://127.0.0.1:8999/healthz
```

服务默认发布到宿主机 `127.0.0.1:8999`，配置 Token 后请求带上 `Authorization: Bearer <token>`。空 Token 保留本机免鉴权用法；共享访问时配置凭据及私网或 HTTPS 反向代理。

Dockerfile 用项目指定的 Go/Rust 版本构建二进制，在运行镜像安装 Chromium 与中文字体，以 `htmlrender` 用户启动服务。命名卷 `htmlrender-data` 挂载到 `/var/lib/htmlrender`，其中 `runtime` 保存实例控制状态。

```fish
docker compose logs htmlrender
docker compose down
```

`down` 保留命名卷；`down --volumes` 会删除该项目的存储数据，适用于开发指南创建的临时测试实例。镜像更新后重新执行 `up --build --wait`。

## 直接使用镜像

```fish
docker build -t htmlrender:local .
docker run --rm --init -p 127.0.0.1:8999:8999 \
    -e HTMLRENDER_TOKEN \
    -v htmlrender-data:/var/lib/htmlrender htmlrender:local
```

镜像默认运行 `h2i serve`，监听容器内 `0.0.0.0:8999`，两个引擎都可通过请求的 `engine` 选择。覆盖命令时保留需要的 `--runtime-dir` 和 `--chrome` 设置；命令参数见 `h2i help`。

## 请求与验证

`POST /v1/render` 接收与 Go SDK 相同的请求字段，返回图片字节。图片、CSS、字体使用 `Assets` 随包传递，避免依赖调用方的本机目录。完整调用见 [README](../README.zh-CN.md)，容器内真实双引擎检查见[开发指南](development.zh-CN.md)。

健康检查读取 `/healthz`，返回实例与引擎状态；任一引擎初始化失败或报告运行故障时返回 HTTP 503。Chromium 退出后，后续新请求重建浏览器；执行中失败的页面保留错误，恢复后健康检查返回 200。渲染失败时检查响应正文和服务日志。

服务登记 `chromium` 时，`GET /healthz` 返回顶层 `"capabilities":["restricted"]`，否则返回空数组。Core 仅在健康检查为 200 且包含该能力时提交模型内容，由可信调用方固定 `engine: "chromium"` 和 `restricted: true`。能力缺失或渲染失败时停止请求，禁止改用普通渲染重试。

受限 HTML 和 Markdown 禁用页面脚本并拦截外部资源，图片和字体使用内联 `data:` URL。Blitz、非空 `base_url` 和非空 `assets` 会被拒绝。服务仍接受普通请求，凭据仅交给可信调用方。

## 运行边界

默认 Docker 环境中的 Chromium 缺少可用进程沙箱。镜像内的专用启动脚本显式传入 `--no-sandbox`；外层容器、挂载和网络配置构成该镜像的运行隔离，接入的调用方须受信。

Chromium 能执行提交页面的脚本；两个引擎都能加载渲染账号可访问的资源。服务用于受信调用方，容器只挂载运行所需状态、字体和素材，网络访问按部署需要控制。各业务插件在自己的配置中将 Token 标记为 secret。

SDK 的客户端关闭不停止共享服务。CLI 收到 SIGTERM 后等待已进入的任务退出并关闭引擎；Compose 使用 init 进程处理浏览器子进程。验证时使用独立项目与合成数据，完成后关闭测试实例。
