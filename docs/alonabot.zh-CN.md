# 在 AlonaBot 中使用 htmlrender

独立运行 htmlrender 服务，业务插件使用通用 HTTP 客户端直连。服务地址与凭据由各业务插件自己的配置管理。

[English](alonabot.md)

## 配置业务插件

按[服务部署说明](../README.zh-CN.md#部署共享服务)启动渲染端，在业务插件的 `plugin_config_schema.json` 中声明连接字段：

```json
{
  "endpoint": {"type": "string", "description": "Rendering service URL", "default": "http://127.0.0.1:8999"},
  "token": {"type": "string", "description": "Rendering service bearer token", "secret": true}
}
```

在业务插件的配置页面填写 `endpoint` 与 secret `token`，通过 `c.Config()` 读取。连接地址从业务插件的运行环境访问；插件与服务位于不同容器时，填写可达的服务名或地址。

## 在自己的插件中调用

```fish
go get github.com/AlonaBot/htmlrender/sdk/client@main
```

```go
import (
    "github.com/AlonaBot/AlonaBot/sdk"
    "github.com/AlonaBot/AlonaBot/sdk/media"
    "github.com/AlonaBot/htmlrender/sdk/client"
    "github.com/AlonaBot/htmlrender/sdk/htmlrender"
)

p.Command("card").Handle(func(c *sdk.Context) error {
    values := c.Config()
    connection, err := client.New(client.Config{
        Endpoint: values.String("endpoint"),
        Token: values.String("token"),
    })
    if err != nil {
        return err
    }
    defer connection.Close()
    result, err := connection.Render(c, htmlrender.Request{
        HTML: `<article id="card">来自插件的卡片</article>`,
        Engine: htmlrender.Blitz,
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

`client.New` 创建持有 `endpoint` 与 `token` 快照的 HTTP 客户端，由调用方持有并关闭。此例每次处理命令时读取当前配置；每次渲染继承传入 context 的期限与取消。

`sdk/client` 支持 `CGO_ENABLED=0` 构建。Blitz、Chromium 和字体由渲染服务管理；AlonaBot SDK 在本仓用于真实 Core 集成测试和测试插件，版本与其他依赖统一由根目录的 `go.mod` 维护。

## 验证 Core 与媒体发送

```fish
env CGO_ENABLED=0 go test -tags integration -v ./tests/integration/alonabot
```

集成测试启动真实 Core、`tests/testdata/profilecard` 中的测试插件、测试 Adapter 和真实 Chromium HTTP 渲染服务。测试插件自行配置连接并通过 `sdk/client` 直连，检查普通资料卡与超过 1 MiB 的图片，包括 Adapter 收到的字节及上传媒体引用。需安装 Chrome，可通过 `CHROME_BIN` 指定路径。测试使用独立临时 Core 数据目录。
