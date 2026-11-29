# Use htmlrender from AlonaBot

Run htmlrender as a separate service and connect from each business plugin with the general HTTP client. Each plugin manages the service endpoint and token in its own configuration.

[简体中文](alonabot.zh-CN.md)

## Configure your business plugin

Start a rendering service using the [service instructions](../README.md#deploy-a-shared-service). Declare the connection fields in your business plugin's `plugin_config_schema.json`:

```json
{
  "endpoint": {"type": "string", "description": "Rendering service URL", "default": "http://127.0.0.1:8999"},
  "token": {"type": "string", "description": "Rendering service bearer token", "secret": true}
}
```

Set `endpoint` and secret `token` on that plugin's configuration page and read them through `c.Config()`. The endpoint must be reachable from the business plugin's runtime environment; use a reachable service name or address when the plugin and renderer run in separate containers.

## Call from your own plugin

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
        HTML: `<article id="card">Hello from a plugin</article>`,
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

`client.New` creates an HTTP client holding a snapshot of `endpoint` and `token`. The caller owns and closes it. This example reads the current configuration for each command; every render inherits the supplied context's deadline and cancellation.

`sdk/client` supports builds with `CGO_ENABLED=0`. The rendering service owns Blitz, Chromium and fonts. This repository uses the AlonaBot SDK for real Core integration tests and the test plugin; its version is maintained with the other dependencies in the root `go.mod`.

## Verify Core and media delivery

```fish
env CGO_ENABLED=0 go test -tags integration -v ./tests/integration/alonabot
```

The integration test starts the real Core, the fixture plugin in `tests/testdata/profilecard`, a test Adapter and a real Chromium-backed HTTP service. The test plugin configures its own connection and calls `sdk/client` directly. It verifies the normal profile card and a rendered image larger than 1 MiB, including the captured Adapter bytes and uploaded media reference. Chrome must be installed; `CHROME_BIN` selects its executable when needed. The test uses its own temporary Core data directory.
