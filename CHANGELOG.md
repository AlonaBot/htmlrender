# Changelog

User-visible changes are recorded under Unreleased until a version is published. Entries follow [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [0.1.0] - 2026-12-01

First release.

### Added

- Go library at the module root `github.com/AlonaBot/htmlrender`: `htmlrender.New` renders HTML or Markdown into PNG or JPEG through registered engines, with per-engine `Concurrency`, lazy initialization, `Warmup`, `Status` and `Close`.
- Two engines: `engine/blitz` renders static HTML/CSS on the CPU through a Rust/C static library; `engine/chromium` uses Chrome/Chromium, shares one browser across concurrent renders and recreates it after a disconnect.
- Render options for viewport size, device scale factor, viewport-only or full-page output, clip rectangles, element selectors, JPEG quality, transparent backgrounds and resource timeouts.
- Request-local `Assets` bundles, built with `AssetsFromFS`, serve fonts, CSS and images with the card; `BaseURL` loads relative resources from the rendering host instead.
- `client` package for calling a rendering service; it builds with `CGO_ENABLED=0`.
- `server` package exposing `POST /v1/render` and `GET /healthz` as an `http.Handler`, with optional Bearer token authentication. Health checks return HTTP 503 while an engine is failing.
- `h2i` CLI: `render` runs in process or calls a service through `--endpoint`; `start`, `serve`, `status` and `stop` manage a persistent local service on macOS and Linux.
- Dockerfile and Docker Compose deployment with Blitz, Chromium and Chinese fonts.
- Guides for custom HTML and templates, AlonaBot plugin integration, deployment and native builds, in Chinese and English.

[Unreleased]: https://github.com/AlonaBot/htmlrender/compare/v0.1.0...main
[0.1.0]: https://github.com/AlonaBot/htmlrender/releases/tag/v0.1.0
