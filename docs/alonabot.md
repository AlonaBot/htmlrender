# Use htmlrender from AlonaBot

Load the configuration plugin alongside your business plugins. It shares the endpoint and token; each business plugin sends its HTML and bundled resources directly to the rendering service.

[简体中文](alonabot.zh-CN.md)

## Configure the connection

Start a rendering service using the [service instructions](../README.md#deploy-a-shared-service). From the repository root, use the AlonaBot CLI matching the SDK version in `go.mod`:

```fish
alonabot check ./sdk/alonabot/plugin
```

Load `sdk/alonabot/plugin` in your bot and set its `endpoint` and secret `token` in the configuration page. Business plugins call `Connect` as shown below.

## Call from your own plugin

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
        HTML: `<article id="card">Hello from a plugin</article>`,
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

`Connect` calls the typed `htmlrender/connection` Service. It returns a client holding a snapshot of `endpoint` and `token`; connect again after configuration changes. The service is available to enabled plugins, which receive the token and should handle it as a secret. The client owns its connections; callers close it when finished. Each render uses the supplied context, including its deadline and cancellation.

The SDK version is maintained in the root `go.mod` together with the rendering dependencies. `sdk/alonabot` and `sdk/client` support builds with `CGO_ENABLED=0`.

## Verify Core and media delivery

```fish
env CGO_ENABLED=0 go test -tags integration -v ./tests/integration/alonabot
```

The integration test starts the real Core, the configuration plugin, the fixture plugin in `tests/testdata/profilecard`, a test Adapter and a real Chromium-backed HTTP service. It verifies the normal profile card and a rendered image larger than 1 MiB, including the captured Adapter bytes and uploaded media reference. Chrome must be installed; `CHROME_BIN` selects its executable when needed. The test uses its own temporary Core data directory.
