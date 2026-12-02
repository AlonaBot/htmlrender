# 用模板渲染自己的 HTML

[English](templates.md)

先用模板引擎把业务数据填入 HTML，再将结果传给 `htmlrender.Request.HTML`。这里使用 Go 标准库 `html/template`，通过 HTTP SDK 请求独立运行的服务。模板、数据和素材由调用方管理；修改这条调用路径时同步本指南与英文版本。

## 准备 HTML 模板

在自己的 Go 项目中创建 `card.html.tmpl`：

```html
<!doctype html>
<html>
<head><meta charset="utf-8"></head>
<body style="margin:0">
  <article id="card" style="width:600px;padding:24px;background:#fff">
    <h1>{{.Name}}</h1>
    <p>积分：{{.Score}}</p>
  </article>
</body>
</html>
```

`html/template` 按 HTML 上下文转义动态数据。业务字段按普通字符串传入；模板语法和自定义函数由所选模板引擎处理。

## 执行模板并请求渲染

将下面的函数放入自己的 Go 包，调用 `renderCard(ctx, endpoint, token)`。服务地址例如 `http://127.0.0.1:8999`；免鉴权服务的 `token` 传空字符串。

```go
import (
    "bytes"
    "context"
    "html/template"
    "os"

    "github.com/AlonaBot/htmlrender"
    "github.com/AlonaBot/htmlrender/client"
)

func renderCard(ctx context.Context, endpoint, token string) error {
    tmpl, err := template.ParseFiles("card.html.tmpl")
    if err != nil {
        return err
    }
    var markup bytes.Buffer
    if err := tmpl.Execute(&markup, struct {
        Name  string
        Score int
    }{Name: "林间来信", Score: 128}); err != nil {
        return err
    }

    c, err := client.New(client.Config{Endpoint: endpoint, Token: token})
    if err != nil {
        return err
    }
    defer c.Close()

    request := htmlrender.Request{
        HTML:   markup.String(),
        Engine: htmlrender.Blitz,
        Options: htmlrender.Options{
            ViewportWidth: 800, Selector: "#card",
        },
    }
    result, err := c.Render(ctx, request)
    if err != nil {
        return err
    }
    return os.WriteFile("card.png", result.ImageBytes, 0644)
}
```

输出为 `card.png`。如果已有完整 HTML，直接读取文件字节并赋给 `Request.HTML`。其他模板引擎也按同样顺序先生成 HTML 字符串，再调用 `Render`。

## 随请求传递 CSS、图片和字体

在模板中使用相对路径，例如 `<link rel="stylesheet" href="styles/card.css">` 和 `<img src="images/avatar.png">`。将对应文件放在 `assets/styles/card.css`、`assets/images/avatar.png`，在上例调用 `c.Render` 前填入资源：

```go
request.Assets, err = htmlrender.AssetsFromFS(os.DirFS("assets"))
if err != nil {
    return err
}
```

资源路径相对于 `assets`，目录结构随请求保留；CSS 可通过 `../fonts/...` 引用字体。使用 `embed.FS` 时，可先用 `fs.Sub` 取素材子目录，再交给 `AssetsFromFS`。具体规则见 [README 的资源说明](../README.zh-CN.md#随卡片传递字体与图片)。

## 在当前进程内渲染

模板和请求构造过程相同。导入 `github.com/AlonaBot/htmlrender/engine/blitz`，将 HTTP 客户端替换为本地 Renderer：

```go
renderer, err := htmlrender.New(htmlrender.Config{
    DefaultEngine: htmlrender.Blitz,
    Engines: map[htmlrender.EngineName]htmlrender.EngineConfig{
        htmlrender.Blitz: {New: blitz.New()},
    },
})
if err != nil {
    return err
}
defer renderer.Close()

result, err := renderer.Render(ctx, request)
```

本地 Blitz 按[原生链接指南](../native/README.zh-CN.md)构建；HTTP 客户端支持 `CGO_ENABLED=0`。两种调用都从 `result.ImageBytes` 取得图片，处理 `err` 后可保存文件，或按 [AlonaBot 接入指南](alonabot.zh-CN.md)发送给用户。
