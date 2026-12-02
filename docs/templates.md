# Render your own HTML with templates

[简体中文](templates.zh-CN.md)

Fill an HTML template with your application data, then pass the result to `htmlrender.Request.HTML`. This guide uses Go's standard `html/template` package and the HTTP SDK to call a separately running service. The caller owns templates, data and assets. Update both translations when this flow changes.

## Prepare an HTML template

Create `card.html.tmpl` in your Go project:

```html
<!doctype html>
<html>
<head><meta charset="utf-8"></head>
<body style="margin:0">
  <article id="card" style="width:600px;padding:24px;background:#fff">
    <h1>{{.Name}}</h1>
    <p>Score: {{.Score}}</p>
  </article>
</body>
</html>
```

`html/template` escapes dynamic data according to its HTML context. Pass application fields as ordinary strings; your chosen template engine handles its syntax and custom functions.

## Execute the template and render

Add this function to your own Go package and call `renderCard(ctx, endpoint, token)`. An example endpoint is `http://127.0.0.1:8999`; pass an empty token for a service running without authentication.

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
    }{Name: "Forest Letters", Score: 128}); err != nil {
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

The output is `card.png`. For existing HTML, read the file bytes and assign them directly to `Request.HTML`. Other template engines follow the same sequence: generate an HTML string, then call `Render`.

## Bundle CSS, images and fonts

Use relative paths in the template, such as `<link rel="stylesheet" href="styles/card.css">` and `<img src="images/avatar.png">`. Store the corresponding files at `assets/styles/card.css` and `assets/images/avatar.png`, then populate the request before calling `c.Render`:

```go
request.Assets, err = htmlrender.AssetsFromFS(os.DirFS("assets"))
if err != nil {
    return err
}
```

Paths are relative to `assets`, preserving the directory structure during transport. CSS can reference fonts through `../fonts/...`. For `embed.FS`, use `fs.Sub` to select the asset directory before passing it to `AssetsFromFS`. See the [README asset guide](../README.md#send-fonts-and-images-with-the-card) for the full rules.

## Render inside the current process

Keep the same template and request. Import `github.com/AlonaBot/htmlrender/engine/blitz` and replace the HTTP client with a local renderer:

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

Follow the [native linking guide](../native/README.md) for local Blitz builds. The HTTP client supports `CGO_ENABLED=0`. Both calls return image bytes in `result.ImageBytes`; handle `err`, then save the file or send the image using the [AlonaBot guide](alonabot.md).
