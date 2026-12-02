## [0.1.0] - 2026-12-01

This is the first htmlrender release. Render HTML and Markdown cards into images inside a Go program, through a shared HTTP service, or from the `h2i` CLI.

### Added

- Go programs can render HTML or Markdown into PNG or JPEG with `htmlrender.New`, registering engines with per-engine `Concurrency`. Engines initialize on first use; `Warmup`, `Status` and `Close` manage their lifecycle.
- Callers can choose between two engines: `engine/blitz` renders static HTML/CSS on the CPU through a Rust/C static library, and `engine/chromium` uses Chrome/Chromium with JavaScript, sharing one browser across concurrent renders and recreating it after a disconnect.
- Render options cover viewport size, device scale factor, viewport-only or full-page output, clip rectangles, element selectors, JPEG quality, transparent backgrounds and resource timeouts.
- Cards can carry their fonts, CSS and images in a request-local `Assets` bundle built with `AssetsFromFS`, or load relative resources from the rendering host through `BaseURL`.
- Applications can call a rendering service with the `client` package, which builds with `CGO_ENABLED=0`.
- Servers can expose `POST /v1/render` and `GET /healthz` through the `server` package's `http.Handler`, with optional Bearer token authentication. Health checks return HTTP 503 while an engine is failing.
- The `h2i` CLI renders in process or through `--endpoint`; `start`, `serve`, `status` and `stop` manage a persistent local service on macOS and Linux.
- The Dockerfile and Docker Compose configuration run a shared service with Blitz, Chromium and Chinese fonts.
- Guides cover custom HTML and templates, AlonaBot plugin integration, deployment and native builds.

[0.1.0]: https://github.com/AlonaBot/htmlrender/releases/tag/v0.1.0
