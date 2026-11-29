# 构建 Blitz 桥接

HTTP 客户端和 Chromium 后端使用普通 Go 构建流程。导入 `backend/blitz` 的程序显式链接 Rust 静态库。

```fish
make native
set -x CGO_LDFLAGS "$PWD/native/blitz-c/target/release/libblitz.a"
go build -o /tmp/htmlrender-embedded ./examples/embedded
```

其他 Go module 先在本仓库的可写源码检出中运行 `make native`，构建应用时通过 `CGO_LDFLAGS` 指定静态库绝对路径。Go module 缓存提供头文件与 Go 源码，原生构建产物保留在可写检出中。`make build` 自动设置链接路径，并强制重链接原生变更；其他本地命令遇到仅修改 Rust 的情况时，通过 Go 的 `-a` 参数重新链接。

需要 Rust 1.91+、C 编译器和 Go 1.27+；Linux 链接还需 Fontconfig 开发文件。验证平台为 macOS arm64、Linux amd64；CLI 本地服务控制通过 macOS/Linux 的 Unix socket 实现。

`blitz-c` 来自 xo/blitz-c 的 `e60aa39a95e8465817926550de5eb21afe531f28`，Go 绑定来自 xo/blitz v0.5.0，各自许可保留在原目录。项目修改了资源失败、超时、长图尺寸错误的传播、非整数 DPR 取整，以及 Selector 截图；升级时核对这些行为。

Rust 依赖由 `Cargo.lock` 固定，构建使用 `--locked --no-default-features --features tls-ring`。CPU 渲染的物理尺寸上限为 65408×65532，超限返回错误；PNG 编码和手动裁剪由 Go 完成。

`native/blitz-dom` 保留同一固定版本的 DOM 源码及原许可，补丁通过 `take_resource_errors` 交回原始解码错误；独立 manifest 展开上游 workspace 配置，其他依赖沿用原锁定版本。桥接只在没有在途资源、已消费送达消息且当前布局未触发新请求时结束结算。
