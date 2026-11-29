# 在 AlonaBot 中使用 htmlrender

将配置插件和业务插件一起加载。配置插件共享服务地址与凭据，各业务插件将 HTML 和随包资源直接发送到渲染服务。

[English](alonabot.md)

## 配置连接

按[服务部署说明](../README.zh-CN.md#部署共享服务)启动渲染端，在仓库根目录使用与 `go.mod` 中 SDK 版本一致的 AlonaBot CLI：

```fish
alonabot check ./sdk/alonabot/plugin
```

在 Bot 中加载 `sdk/alonabot/plugin`，然后在配置页面填写它的 `endpoint` 和 secret `token`。业务插件通过下文的 `Connect` 取得连接。

## 在自己的插件中调用

```fish
go get github.com/AlonaBot/htmlrender/sdk/alonabot@main
```

```go
import (
    "github.com/AlonaBot/AlonaBot/sdk"
    "github.com/AlonaBot/AlonaBot/sdk/media"
    "github.com/AlonaBot/htmlrender/sdk/htmlrender"
    render "github.com/AlonaBot/htmlrender/sdk/alonabot"
)

p.Command("card").Handle(func(c *sdk.Context) error {
    connection, err := render.Connect(c)
    if err != nil {
        return err
    }
    defer connection.Close()
    result, err := connection.Render(c, htmlrender.Request{
        HTML: `<article id="card">来自插件的卡片</article>`,
        Engine: htmlrender.Chromium,
        Options: htmlrender.Options{Selector: "#card"},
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

SDK 版本与渲染依赖统一在根目录的 `go.mod` 中维护。`sdk/alonabot` 与 `sdk/client` 均支持 `CGO_ENABLED=0` 构建。

## 验证 Core 与媒体发送

```fish
env CGO_ENABLED=0 go test -tags integration -v ./tests/integration/alonabot
```

集成测试启动真实 Core、配置插件、`tests/testdata/profilecard` 中的测试插件、测试 Adapter 和真实 Chromium HTTP 渲染服务，检查普通资料卡与超过 1 MiB 的图片，包括 Adapter 收到的字节及上传媒体引用。需安装 Chrome，可通过 `CHROME_BIN` 指定路径。测试使用独立临时 Core 数据目录。
