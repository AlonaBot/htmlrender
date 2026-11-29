# 开发 htmlrender

[English](development.md)

本文维护环境、验证、失败复现和 Git 交付流程；工具链、检查或运行契约变化时更新。代码与注释遵循[编码规范](coding-standards.zh-CN.md)，包归属见[架构](../ARCHITECTURE.md)。

## 准备环境

在仓库根目录运行命令。Go 版本由 `.tool-versions` 和 `go.mod` 声明，本机用 asdf；Rust 桥接使用现有 Cargo 锁文件。需要 C 编译器，Linux 需要 Fontconfig 开发文件，真实 Chromium 测试需要浏览器与中文字体。

```fish
asdf install
make check
make build
./bin/h2i version
```

原生链接与升级步骤见[原生构建](../native/README.zh-CN.md)。容器在多阶段构建中提供同一套 Go/Rust 工具链，运行方法见[部署指南](deployment.zh-CN.md)。

## 按改动选择验证

| 改动 | 命令与判定 |
| --- | --- |
| 文档、注释、命名与包依赖 | `make check`，检查格式、依赖边、包文档、导出注释前缀和文档目标 |
| Go 实现或公开 SDK | `make vet`、`make test`；同时构建受影响消费者 |
| 引擎、资源、HTTP、取消或生命周期 | `make integration`，真实本地／HTTP × 两引擎，相关路径启用 race |
| AlonaBot 接入 | `env CGO_ENABLED=0 go test -count=1 -tags integration ./tests/integration/alonabot`；运行真实 Core、HTTP 客户端直连与媒体流程 |
| 容器与部署 | Compose 构建并启动隔离项目，执行下面的容器检查，再关闭该项目 |

`make test` 的普通协议测试使用合成像素；`make integration` 生成真实图片。设置 `HTMLRENDER_OUTPUT_DIR` 可将真实渲染图片保存到指定目录；测试读取 `CHROME_BIN` 选择浏览器。`sdk/client`、`sdk/htmlrender`、AlonaBot 测试插件和 Chromium 后端支持 `CGO_ENABLED=0`，Blitz 按原生指南显式链接静态库。

```fish
set -x HTMLRENDER_OUTPUT_DIR "$PWD/tmp/rendered"
make integration
```

检查通过后，只有新改动、失败或未解决问题才重跑；一次性验证放在 `*_local_test.go` 或 `tmp/test/`，避免把临时实验加入永久测试。

## 容器检查

测试实例使用独立 Compose 项目与合成凭据。测试需要本机 8999 端口空闲；已有服务使用该端口时，先选择独立的测试端口配置。

```fish
set -x HTMLRENDER_TOKEN container-integration-token
docker compose -p htmlrender-smoke up --build --wait
env CGO_ENABLED=0 HTMLRENDER_TEST_ENDPOINT=http://127.0.0.1:8999 \
    go test -count=1 -tags container -run TestContainerRendering ./tests/integration
docker compose -p htmlrender-smoke down --volumes
```

容器测试通过公开客户端向两个真实引擎发送同一份中文卡片与资源，解码 PNG、检查尺寸，再验证错误引擎与持久化图片引用。结束时仅移除测试项目及其数据卷；日常运行的数据保留命令见部署指南。

## 复现成功与失败

最短成功路径是 README 的资料卡命令。库请求依次经过输入校验、任务槽、资源服务、后端和编码；HTTP 错误保留状态与完整正文，Renderer 返回错误链。

- HTTP `401`：核对调用方 Token 与运行端 `HTMLRENDER_TOKEN`；健康检查继续公开，日志与诊断材料省略真实凭据。
- HTTP `400` 且含 `unknown engine`：输入已到达通用接口，在 Renderer 入口被拒绝；使用 `blitz` 或 `chromium`。
- 缺资源或网络失败：错误包含资源地址，核对运行端网络与 `Assets` 相对路径；CSS 内的路径按目录解析。
- Rust 静态库已更新但 Go 行为仍旧：使用 `make build` 重链接程序，原生测试用 `-count=1`；诊断依据和限制见原生构建指南。
- Chromium 启动失败：查看完整启动错误与 `docker compose logs htmlrender`，核对镜像中的浏览器路径和容器配置。
- `address already in use`：查看该实例的监听设置和占用进程，使用独立运行目录与监听地址进行测试。

CI 的 `Rendering and integration` 工作流运行格式／工程检查、构建、真实渲染、AlonaBot 及容器路径，并上传真实图片。工作流中的检查是自动化入口；远端分支保护由仓库设置决定。

## 规则与检查的对应关系

| 规则及来源 | 负责模块 | 检查与触发 | 状态 |
| --- | --- | --- | --- |
| 根目录无 Go 实现，静态依赖符合架构 | `scripts/check`、各 Go 包 | `make check`，CI 工程检查 | 可执行 |
| 包文档唯一，导出注释以标识符开头，代码经 gofmt | 编码规范、注释技能 | `make check`，CI 工程检查 | 可执行；含义由审查判断 |
| 文档路由使用可读取的相对目标 | 工程文档 | `make check`；锚点与内容人工检查 | 可执行目标存在检查 |
| 同一资源包经两引擎、本地与 HTTP 保持结果含义 | 渲染 SDK、后端、HTTP | `make integration`，真实解码与 race | 集成检查 |
| 远程 SDK 保持无 CGO 构建 | 客户端与 AlonaBot 测试插件 | CI `CGO_ENABLED=0` 构建、真实 Core 测试 | 集成检查 |
| 容器可运行两引擎并写入配置的数据卷 | Dockerfile、Compose | 容器构建、`TestContainerRendering` | 集成检查 |

新增的结构检查以合法工程与违反依赖、注释、根目录或文档引用的本地 fixture 验证。新会话是否自动读取说明文件需在新会话验证；本会话的文件检查只证明路由和内容可读取。

## Git 交付

从最新 `origin/main` 在独立 worktree 的工作分支推进；读取并保留已有 diff。提交、推送、合并、标签和发布按本次用户授权执行，产品变更与必要公共文档一起交付。记录实际命令、平台、结果和影响接受条件的未运行项；公开用法变更同步中英文指南与 Changelog。
