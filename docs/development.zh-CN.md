# 开发 htmlrender

[English](development.md)

本文维护环境、验证、失败复现和 Git 交付流程；工具链、检查或运行契约变化时更新。代码与注释遵循[编码规范](coding-standards.zh-CN.md)，包归属见[架构](../ARCHITECTURE.md)。

## 准备环境

在仓库根目录运行命令。本机用 asdf 按 `.tool-versions` 安装 Go，`go.mod` 声明最低版本；Rust 桥接使用现有 Cargo 锁文件。需要 C 编译器，Linux 需要 Fontconfig 开发文件，真实 Chromium 测试需要浏览器与中文字体。

```fish
asdf install
make build
./bin/h2i version
```

原生链接与升级步骤见[原生构建](../native/README.zh-CN.md)。容器在多阶段构建中提供同一套 Go/Rust 工具链，运行方法见[部署指南](deployment.zh-CN.md)。

## 按改动选择验证

| 改动 | 命令与判定 |
| --- | --- |
| 文档、注释、命名与包依赖 | 审查内容、链接和调用关系；Go 代码使用 `gofmt` 格式化 |
| Go 实现或公开 SDK | `make vet`、`make lint`、`make test`；同时构建受影响消费者 |
| 引擎、资源、HTTP、取消或生命周期 | `make integration`，真实本地／HTTP × 两引擎，相关路径启用 race |
| 容器与部署 | Compose 构建并启动隔离项目，执行下面的容器检查，再关闭该项目 |

`make test` 的普通协议测试使用合成像素；`make integration` 生成真实图片。设置 `HTMLRENDER_OUTPUT_DIR` 可将真实渲染图片保存到指定目录；测试读取 `CHROME_BIN` 选择浏览器。根包、`client`、`server` 和 `engine/chromium` 支持 `CGO_ENABLED=0`，Blitz 按原生指南显式链接静态库。

```fish
set -x HTMLRENDER_OUTPUT_DIR "$PWD/tmp/rendered"
make integration
```

检查通过后，只有新改动、失败或未解决问题才重跑；一次性验证放在 `*_local_test.go` 或 `tmp/test/`，避免把临时实验加入永久测试。

## 仓库与静态检查

仓库根的 [`.pre-commit-config.yaml`](../.pre-commit-config.yaml) 在提交时对暂存的 Go 文件运行 `gofmt -w` 与 Core 的[注释检查](https://github.com/AlonaBot/AlonaBot/blob/v0.6.0-dev.0/scripts/commentcheck/main.go)（`-fix` 自动补正 step 注释的空行，并报告编号与文档注释写法的问题），再运行 `golangci-lint run`。安装 [pre-commit](https://pre-commit.com/) 与 golangci-lint 后在仓库根执行一次 `pre-commit install`；钩子修改了文件时提交会中止，检查改动后重新暂存并提交。CI 运行同样的检查。

```fish
bash scripts/check-repository.sh
git diff --check
gofmt -l *.go client cmd engine internal server tests
make lint
```

`make lint` 先构建原生静态库，再用 golangci-lint v2.15.0 的 standard 规则全量检查普通、integration 与 container 构建标签。CI 使用相同版本与规则；所有存量问题和新增问题一起检查。已有本机工具可直接使用，安装新工具前按依赖约定取得批准。

仓库门禁拒绝提交本机维护资料、运行数据、临时测试与凭据；`*_local_test.go`、`tmp/` 等留在本机。公共技能保留在 `.agents/skills/*/SKILL.md`，示例凭据文件使用 `.env.example`。规则由 `scripts/check-repository.sh` 维护。

## 容器检查

测试实例使用独立 Compose 项目与合成凭据。测试需要本机 8999 端口空闲；已有服务使用该端口时，先选择独立的测试端口配置。

```fish
set -x HTMLRENDER_TOKEN container-integration-token
docker compose -p htmlrender-smoke up --build --wait
env CGO_ENABLED=0 HTMLRENDER_TEST_ENDPOINT=http://127.0.0.1:8999 \
    go test -count=1 -tags container -run TestContainerRendering ./tests/integration
docker compose -p htmlrender-smoke down --volumes
```

容器测试通过公开客户端向两个真实引擎发送同一份中文卡片与资源，解码 PNG、检查尺寸，再验证错误引擎经 HTTP 返回的状态与原因。结束时仅移除测试项目及其数据卷；日常运行的数据保留命令见部署指南。

## 复现成功与失败

最短成功路径是 README 的资料卡命令。库请求依次经过输入校验、等待空闲引擎实例、资源服务、引擎渲染和编码；HTTP 错误保留状态与完整正文，Renderer 返回错误链。

- HTTP `401`：核对调用方 Token 与运行端 `HTMLRENDER_TOKEN`；健康检查继续公开，日志与诊断材料省略真实凭据。
- HTTP `400` 且含 `unknown engine`：输入已到达通用接口，在 Renderer 入口被拒绝；使用 `blitz` 或 `chromium`。
- 缺资源或网络失败：错误包含资源地址，核对运行端网络与 `Assets` 相对路径；CSS 内的路径按目录解析。
- Rust 静态库已更新但 Go 行为仍旧：使用 `make build` 重链接程序，原生测试用 `-count=1`；诊断依据和限制见原生构建指南。
- Chromium 启动失败：查看完整启动错误与 `docker compose logs htmlrender`，核对镜像中的浏览器路径和容器配置。
- `address already in use`：查看该实例的监听设置和占用进程，使用独立运行目录与监听地址进行测试。

CI 的 `Rendering and integration` 工作流检查仓库文件范围、Git 空白、全仓 Go 格式、`go vet`、全量 golangci-lint，以及纯 Go 包的构建与测试。原生库构建、真实渲染和容器路径只在发布流程和手动触发时运行，并上传真实图片。`PR metadata` 检查标题、说明段落和确认清单；它只读取 PR 元数据。工作流配置是自动化入口，实际运行结果以对应 head 的 Actions 为准；远端分支保护由仓库设置决定。

## Git 交付

从最新 `origin/main` 在独立 worktree 的工作分支推进；读取并保留已有 diff。提交、推送、合并、标签和发布按本次用户授权执行，产品变更与必要公共文档一起交付。记录实际命令、平台、结果和影响接受条件的未运行项；公开用法变更同步中英文指南，并在 `changelog/unreleased/` 记录条目。
