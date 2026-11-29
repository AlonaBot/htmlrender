# 在 AlonaBot 中使用 htmlrender

加载配置插件和资料卡示例后，在聊天中发送 `/profile Flan`。配置插件共享服务地址与凭据，业务插件将 HTML 和随包资源直接发送到渲染服务。

[English](README.md)

## 运行示例

按[服务部署说明](../README.zh-CN.md#部署共享服务)启动渲染端，在本目录使用与 `go.mod` 中 SDK 版本一致的 AlonaBot CLI：

```fish
alonabot check ./plugin
alonabot check ./examples/profilecard
alonabot run ./plugin ./examples/profilecard --data-dir ./tmp/bot
```

在配置页面填写 `htmlrender` 插件的 `endpoint` 和 secret `token`，资料卡插件通过 `engine` 选择 `blitz` 或 `chromium`。两个源码插件使用本地组件 ID，可从检出目录加载。

`/profile [name]` 内嵌示例卡片的素材，转义输入名称，截取 `#card`，再通过 `sdk/media.Image` 发送图片。超过 1 MiB 的图片沿用 SDK 的上传路径。

## 在自己的插件中调用

```fish
go get github.com/AlonaBot/htmlrender/alonabot@main
```

```go
import (
    "github.com/AlonaBot/AlonaBot/sdk"
    "github.com/AlonaBot/AlonaBot/sdk/media"
    t2i "github.com/AlonaBot/htmlrender"
    render "github.com/AlonaBot/htmlrender/alonabot"
)

p.Command("card").Handle(func(c *sdk.Context) error {
    connection, err := render.Connect(c)
    if err != nil {
        return err
    }
    defer connection.Close()
    result, err := connection.Render(c, t2i.Request{
        HTML: `<article id="card">来自插件的卡片</article>`,
        Engine: t2i.Chromium,
        Options: t2i.Options{Selector: "#card"},
    })
    if err != nil {
        return err
    }
    segment, err := media.Image(c, result.Data)
    if err != nil {
        return err
    }
    _, err = c.Send(segment)
    return err
})
```

`Connect` 调用类型化的 `htmlrender/connection` Service，返回持有 `endpoint` 与 `token` 快照的客户端；配置改变后重新连接。该服务向已启用插件开放，取得凭据的插件按 secret 处理。客户端连接由调用方持有，使用结束后关闭；每次渲染继承传入 context 的期限与取消。

AlonaBot SDK 依赖归本 module 持有，父级渲染 module 保持通用 API，HTTP 客户端支持 `CGO_ENABLED=0` 构建。

## 验证 Core 与媒体发送

```fish
env CGO_ENABLED=0 go test -tags integration -v ./...
```

集成测试启动真实 Core、两个插件、测试 Adapter 和真实 Chromium HTTP 渲染服务，检查普通资料卡与超过 1 MiB 的图片，包括 Adapter 收到的字节及上传媒体引用。需安装 Chrome，可通过 `CHROME_BIN` 指定路径。测试使用独立临时 Core 数据目录。
