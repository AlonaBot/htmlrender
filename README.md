English · [简体中文](README.zh-CN.md)

<h1 align="center">htmlrender</h1>

<p align="center">
  <a href="https://github.com/AlonaBot/htmlrender/actions/workflows/ci.yml"><img src="https://github.com/AlonaBot/htmlrender/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue?style=flat-square" alt="MIT"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.27.3-00ADD8?style=flat-square&amp;logo=go&amp;logoColor=white" alt="Go 1.27.3"></a>
  <a href="https://github.com/AlonaBot/htmlrender/releases/latest"><img src="https://img.shields.io/github/v/release/AlonaBot/htmlrender?style=flat-square&amp;color=22B8CF" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/AlonaBot/htmlrender"><img src="https://img.shields.io/badge/Go-Reference-00ADD8?style=flat-square" alt="Go Reference"></a>
</p>

<p align="center">Render HTML and Markdown cards into images from Go.<br>Embed the renderer, run a shared HTTP service, or call one with a lightweight client.</p>

<p align="center">
  <a href="docs/templates.md">Templates</a> ·
  <a href="docs/alonabot.md">AlonaBot integration</a> ·
  <a href="docs/deployment.md">Deployment</a> ·
  <a href="native/README.md">Native build</a> ·
  <a href="changelog/README.md">Changelog</a> ·
  <a href="CONTRIBUTING.md">Contributing</a> ·
  <a href="https://github.com/AlonaBot/htmlrender/issues/new">Report an issue</a>
</p>

## Features

- **Two engines**: **Blitz** renders static HTML/CSS on the CPU with a small memory footprint; **Chromium** runs a full browser with JavaScript. Choose per request.
- **Three ways to call**: render in process with `htmlrender.New`, serve `POST /v1/render` from `h2i serve` or Docker Compose, or call a service through `client`, which builds with `CGO_ENABLED=0`.
- **Self-contained cards**: send fonts, CSS and images with the request as `Assets`; relative paths keep their meaning.
- **Precise output**: capture an element by selector or a clip rectangle, choose viewport-only or full-page output, scale by DPR, and write PNG with transparency or JPEG.
- **Shared rendering**: per-engine concurrency, lazy initialization, health checks and Chromium recovery let several bots share one renderer.

## Choose an entry point

| Use case | Entry point |
| --- | --- |
| Small server or several bots sharing a renderer | `client` → a service you operate |
| Rendering inside a Go application | `htmlrender.New` with the required engines |
| Shell commands and a persistent local service | `cmd/h2i` |
| AlonaBot plugins calling a rendering service | `client` with the plugin's endpoint and token |

The main Go package `htmlrender` is the module root, `github.com/AlonaBot/htmlrender`; the CLI executable is `h2i`.

Public packages are the root package, `client`, `server`, `engine/blitz` and `engine/chromium`. CLI process management and native bindings live under `internal`, and integration tests and their resources under `tests`. All Go packages share the root `go.mod`.

## Call a remote service

```fish
go get github.com/AlonaBot/htmlrender@latest
```

```go
import (
    "github.com/AlonaBot/htmlrender"
    "github.com/AlonaBot/htmlrender/client"
)

c, err := client.New(client.Config{
    Endpoint: "https://render.example.com",
    Token:    token,
})
if err != nil {
    return err
}
defer c.Close()

result, err := c.Render(ctx, htmlrender.Request{
    HTML: `<article id="card" style="width:600px;padding:24px"><h1>Hello, world</h1></article>`,
    Engine: htmlrender.Chromium,
    Options: htmlrender.Options{ViewportWidth: 800, Selector: "#card"},
})
// result.ImageBytes contains the image bytes; result.Width/Height are physical pixels.
```

The client builds with `CGO_ENABLED=0`. Chrome and the Blitz native library run on the rendering host. Fonts, CSS and images travel with the request using `Assets` as shown below.

## Render inside a Go application

```go
import (
    "github.com/AlonaBot/htmlrender"
    "github.com/AlonaBot/htmlrender/engine/chromium"
)

renderer, err := htmlrender.New(htmlrender.Config{
    DefaultEngine: htmlrender.Chromium,
    Engines: map[htmlrender.EngineName]htmlrender.EngineConfig{
        htmlrender.Chromium: {New: chromium.New(""), Concurrency: 2},
    },
})
if err != nil {
    return err
}
defer renderer.Close()

result, err := renderer.Render(ctx, htmlrender.Request{Markdown: "# A card from Go"})
```

Pass the same renderer to callers in the process. `Concurrency` sets how many renders an engine runs in parallel. Chromium shares one browser across them and creates an independent browser context for each request; Blitz creates one native context for each. Engines initialize on first use; `Warmup(engine)` initializes one early. `Close` waits for admitted tasks and closes initialized engines.

To use Blitz, import `github.com/AlonaBot/htmlrender/engine/blitz`, register `htmlrender.Blitz: {New: blitz.New()}`, and follow the [native linking instructions](native/README.md). An empty default engine selects Blitz; an omitted request engine uses the configured default. Engine failures preserve their cause.

## Send fonts and images with the card

```go
assets, err := htmlrender.AssetsFromFS(os.DirFS("assets"))
if err != nil {
    return err
}
result, err := c.Render(ctx, htmlrender.Request{
    HTML: `<link rel="stylesheet" href="styles/card.css"><article id="card">Hello</article>`,
    Assets: assets,
    Engine: htmlrender.Chromium,
    Options: htmlrender.Options{Selector: "#card", Transparent: true},
})
```

`Assets` maps relative slash-separated paths to file bytes. `AssetsFromFS` also accepts `embed.FS` or an `fs.Sub` view. It rejects symlinks and special files. Nested CSS references such as `../fonts/Roboto.ttf` retain their meaning. A request-local loopback server serves the bundle until rendering finishes; JSON transports byte slices as base64.

Choose either `Assets` or `BaseURL`. `BaseURL` keeps its existing meaning: relative resources load from that address on the **rendering host**. HTTP(S) resource URLs remain available. A `file://` URL reads the rendering host's files. Resource fetch failures return the URL and cause to the caller. Blitz uses upstream decoding behavior, so invalid image bytes can produce a successful render with the image omitted; Chromium reports image decoding failures.

Render templates in the caller, then pass the generated HTML to `Request.HTML`. See [custom HTML and templates](docs/templates.md) for `html/template`, bundled assets and local/HTTP calls. HTML and Markdown are alternative inputs.

## Build and use the CLI

The toolchain uses Go 1.27.3, Rust 1.91 or newer, and a C compiler. Install Chrome/Chromium on the rendering host. Linux additionally needs Fontconfig development files; install Chinese fonts for Chinese cards, for example `libfontconfig1-dev` and `fonts-noto-cjk` on Debian/Ubuntu.

```fish
asdf install
make build
./bin/h2i render tests/testdata/card/card.html \
    --assets-dir tests/testdata/card --selector '#card' \
    --engine blitz --transparent -o card.png
./bin/h2i render tests/testdata/card/card.html \
    --assets-dir tests/testdata/card --selector '#card' \
    --engine chromium --endpoint https://render.example.com -o remote.png
```

`render` runs in the CLI process by default and exits after writing the image. Use `--endpoint` to call an HTTP service; supply its credentials through `HTMLRENDER_TOKEN` or `--token`. Start a persistent service explicitly with `start` or `serve`, then pass its address through `--endpoint` when rendering.

```fish
./bin/h2i start --concurrency 2
./bin/h2i status
./bin/h2i stop
```

Persistent services share an instance for one system user and runtime directory. Startup settings stay effective until stopped. The default directory is the system user cache directory's `t2i-go/default`; `service.log` lives there. `start/status/stop` use a private Unix control socket on macOS/Linux. `stop` waits for active tasks.

Other render flags include `--width`, `--height`, `--dpr`, `--clip x,y,width,height`, `--full-page=false`, `--format jpeg`, `--quality`, `--base-url`, and `--resource-timeout-ms`. Selectors capture the first matching element and are mutually exclusive with `Clip`. Without a selector, full-page output retains at least the viewport height (800×720 by default). DPR scales the output pixels. PNG supports transparency; JPEG composites onto white.

## Deploy a shared service

To skip the local build, [deploy the published GHCR image with Compose](docs/deployment.md#use-the-published-image).

```fish
set -x HTMLRENDER_TOKEN 'a-secret-you-manage'
./bin/h2i serve --listen 127.0.0.1:8999 \
    --runtime-dir /var/lib/htmlrender/runtime
```

Place an HTTPS reverse proxy in front of the loopback listener, or expose it on a private network. Configure clients with that URL and token. An empty token enables unauthenticated operation for the existing local workflow.

Run the renderer as a dedicated user in an isolated container or VM, with only the required fonts and data mounted and with network access controlled for your deployment. Accepted HTML can run scripts in Chromium and load resources accessible to the rendering account. Give endpoint credentials to trusted callers.

| HTTP route | Behavior |
| --- | --- |
| `POST /v1/render` | JSON request → image bytes plus `X-Render-Width`, `X-Render-Height`, `X-Render-Engine`, `X-Render-Duration` |
| `GET /healthz` | Engine/runtime status; token omitted |

The request body is the JSON form of `htmlrender.Request`; option fields use the Go field names in snake case, such as `viewport_width`, `viewport_only`, `format`, `jpeg_quality` and `transparent`, and `resource_timeout_ms` carries `ResourceTimeout` in whole milliseconds. Unknown fields are rejected.

With a configured token, rendering requires `Authorization: Bearer <token>`. The health endpoint remains public. Failures return `{"error":"<complete message>"}` with HTTP 400 for caller-correctable input and 500 otherwise.

Embed the HTTP API in another server with `server.New(renderer, server.Config{Token: token})`, which returns an `http.Handler`.

### Restricted rendering

For model-generated content, first check that `GET /healthz` returns HTTP 200 and `capabilities` includes `restricted`. Then send this request to `POST /v1/render`:

```json
{"engine":"chromium","restricted":true,"markdown":"# Daily summary"}
```

In Go, use `htmlrender.Request{Engine: htmlrender.Chromium, Restricted: true, Markdown: "# Daily summary"}`. Replace `markdown` with `html` to submit a page with CSS and SVG. Raw HTML preserved by Markdown conversion follows the same policy.

Chromium disables page scripts, event handlers and `javascript:` URLs. Inline styles and `data:` images and fonts are allowed. All other resource requests are blocked, including local files, external stylesheets, CSS references, frames and external references in nested SVG. Nonempty `base_url` or `assets`, or selecting Blitz (including by default), yields an `InputError` (HTTP 400). Omitting `restricted` or setting it to `false` preserves ordinary rendering.

Queued requests respond to context cancellation. Chromium cancels the request's browser context. An in-progress Blitz native call completes before its engine instance is released and cancellation is reported. Closing a client releases its idle connections and leaves the service running.

## Resource usage

Measured on 2026-11-29, macOS arm64, release build, a 640×460 card at DPR 1 over loopback HTTP. Startup includes engine warmup; warm rendering is the wall-clock median of the next five requests. RSS is the idle service and all child processes after those renders.

| Engine | Startup (ms) | First HTTP render (ms) | Warm HTTP median (ms) | Idle tree RSS (MiB) |
| --- | ---: | ---: | ---: | ---: |
| blitz | 1736.1 | 73.2 | 26.8 | 55.2 |
| chromium | 587.2 | 266.9 | 183.9 | 873.1 |

After fixing macOS native autorelease accumulation on 2026-11-30, 1100 consecutive Blitz HTTP renders of the same bundled card used 57.9 MiB RSS at request 100 and 60.2 MiB at request 1100, with four concurrent clients and engine concurrency 1. The sample includes bundled fonts, CSS and images.

## Documentation and contributing

| What you want to do | Start here |
| --- | --- |
| Render custom HTML or Go templates | [Custom HTML and templates](docs/templates.md) |
| Call a renderer from an AlonaBot plugin | [AlonaBot integration](docs/alonabot.md) |
| Run a shared service with Docker | [Docker and Compose](docs/deployment.md) |
| Build and link the Blitz native library | [Native build](native/README.md) |
| Change the code or run checks | [Development](docs/development.md) · [Architecture](ARCHITECTURE.md) · [Coding standards](docs/coding-standards.md) |
| Report a problem or submit a change | [Contributing](CONTRIBUTING.md) |
| See what changed between versions | [Changelog](changelog/README.md) |

```fish
make test
make integration
```

`make integration` exercises local/HTTP × Blitz/Chromium with real resources and race detection. It requires Chrome. Release and manual CI runs execute these checks on Linux amd64 and upload the rendered PNGs. macOS arm64 is the local development platform. Platform-specific plugin integration tests belong in the consuming plugin's repository.

## License

Project code uses the [MIT License](LICENSE). The native bridge and test font retain their source licenses; see [third-party notices](THIRD_PARTY_NOTICES.md).
