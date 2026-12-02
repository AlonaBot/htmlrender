# Changelog

User-visible changes are recorded under Unreleased until a version is published. Entries follow [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

### Added

- AlonaBot-based development, test, review, PR and documentation skills; full-repository lint, formatting, file-scope and PR metadata gates.

- Dockerfile and Docker Compose deployment with Chromium, Blitz, Chinese fonts, service health and persistent instance state.
- Repository architecture, development and deployment guides, coding standards and comment workflow.
- Custom HTML and template guides using Go's `html/template`, bundled resources and the existing SDK.

### Changed

- Use descriptive SDK fields such as `Result.ImageBytes` and `Options.DeviceScaleFactor`.

- **Breaking:** rename the Go package from `t2i` to `htmlrender`; its import remains the module root `github.com/AlonaBot/htmlrender`.
- **Breaking:** rename the public SDK around one engine vocabulary. Update imports and identifiers as follows:
  - Packages: `sdk/htmlrender` → module root `github.com/AlonaBot/htmlrender`; `sdk/client` → `client`; `sdk/httpapi` → `server`; `sdk/backend/blitz` → `engine/blitz`; `sdk/backend/chromium` → `engine/chromium`.
  - Engines: `Backend` → `Engine`, `Document` → `Page`; engine names, formats and states use the types `EngineName`, `Format` and `EngineState`. `Config.Engines` is keyed by `EngineName`.
  - Constructors: register `{New: blitz.New()}` and `{New: chromium.New(executable)}`; `chromium.Factory` and the direct Chromium constructor are removed.
  - Options: `Width`/`Height` → `ViewportWidth`/`ViewportHeight`; `FullPage *bool` → `ViewportOnly bool`; `Quality` → `JPEGQuality`; `OmitBackground` → `Transparent`; `ResourceTimeoutMilliseconds int` → `ResourceTimeout time.Duration` in whole milliseconds.
  - Other names: `EngineStatus.Workers` → `Concurrency`; `MarkdownHTML` → `MarkdownToHTML`; `DefaultResourceTimeoutMilliseconds` → `DefaultResourceTimeout`; `MediaTypePNG`/`MediaTypeJPEG` → `Format.MediaType()`; `httpapi.API` → `server.Handler`.
- **Breaking:** `/v1/render` JSON follows the Go field names: `type` → `format`, `quality` → `jpeg_quality`, `omit_background` → `transparent`, `full_page` → `viewport_only` with inverted meaning; `viewport_width`, `viewport_height` and `resource_timeout_ms` are unchanged. Errors return `{"error":"..."}`, response headers `X-Image-Width`/`X-Image-Height` become `X-Render-Width`/`X-Render-Height`, and `/healthz` reports `concurrency` instead of `workers`.
- **Breaking:** rename the CLI to `h2i`, with its source under `cmd/h2i`; build it with `make build` and update executable paths in service commands. The Go package remains `htmlrender` and the existing default local runtime directory remains compatible.
- **Breaking:** `h2i render` renders in process by default and exits after writing the image. Remove `--embedded` from existing commands; use `--endpoint` to call a service explicitly. Persistent services are started through `start` or `serve`.
- Public clients, engines and HTTP handlers live under `client`, `engine/...` and `server` in the root module. All packages share one Go module and its existing pinned dependencies.

### Removed

- Custom repository-structure, import and comment checks and their Makefile/CI entry points.
- **Breaking:** remove the AstrBot-compatible `/text2img/generate` and `/text2img/data/` endpoints, stored images, `httpapi.Config.ImageDirectory` and the `h2i --data-dir` flag. The service only serves `/v1/render` and `/healthz` for AlonaBot callers; remove `--data-dir` from service commands and render through `client`.
- **Breaking:** remove the AlonaBot configuration plugin and `sdk/alonabot` connection service. Business plugins now configure their own endpoint and token and connect through `client`.
- Duplicate demo and example programs. Usage remains in the README; integration resources live under `tests/testdata`.
- The checked-in Blitz DOM source copy. Cargo resolves the pinned upstream dependency; image decoding follows upstream behavior described in the README.
- AlonaBot-specific integration tests and their fixture plugin, along with the AlonaBot SDK and its unused transitive Go dependencies. Platform integration tests are maintained by consuming plugins.

### Fixed

- Preserve selector screenshot failures, underlying input-error causes and resource-close errors.

- Drain macOS CoreText autoreleased objects at the Rust/C rendering boundary, preventing per-request native memory growth in long-running Blitz renderers.
- Recreate a disconnected Chromium browser for a new request without replaying a failed page. Health checks report runtime engine failures with HTTP 503 and return to HTTP 200 after recovery.
