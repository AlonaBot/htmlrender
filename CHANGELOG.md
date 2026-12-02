# Changelog

User-visible changes are recorded under Unreleased until a version is published. Entries follow [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

### Added

- AlonaBot-based development, test, review, PR and documentation skills; full-repository lint, formatting, file-scope and PR metadata gates.

- Dockerfile and Docker Compose deployment with Chromium, Blitz, Chinese fonts, service health and persistent image storage.
- Repository architecture, development and deployment guides, coding standards and comment workflow.
- Custom HTML and template guides using Go's `html/template`, bundled resources and the existing SDK.

### Changed

- Use descriptive SDK fields such as `Result.ImageBytes`, `Options.DeviceScaleFactor` and `Config.ImageDirectory`; the HTTP handler constructor directly returns its handler. HTTP JSON fields retain their existing names.

- **Breaking:** rename the Go package from `t2i` to `htmlrender` and move its import from `github.com/AlonaBot/htmlrender` to `github.com/AlonaBot/htmlrender/sdk/htmlrender`.
- **Breaking:** rename the CLI to `h2i`, with its source under `cmd/h2i`; build it with `make build` and update executable paths in service commands. The Go package remains `htmlrender` and the existing default local runtime directory remains compatible.
- **Breaking:** `h2i render` renders in process by default and exits after writing the image. Remove `--embedded` from existing commands; use `--endpoint` to call a service explicitly. Persistent services are started through `start` or `serve`.
- Public clients, backends and HTTP handlers live under `github.com/AlonaBot/htmlrender/sdk/...`. All packages share one Go module and its existing pinned dependencies.

### Removed

- Custom repository-structure, import and comment checks and their Makefile/CI entry points.
- **Breaking:** remove the AlonaBot configuration plugin and `sdk/alonabot` connection service. Business plugins now configure their own endpoint and token and connect through `sdk/client`.
- Duplicate demo and example programs. Usage remains in the README; integration resources live under `tests/testdata`.
- The checked-in Blitz DOM source copy. Cargo resolves the pinned upstream dependency; image decoding follows upstream behavior described in the README.
- AlonaBot-specific integration tests and their fixture plugin, along with the AlonaBot SDK and its unused transitive Go dependencies. Platform integration tests are maintained by consuming plugins.

### Fixed

- Preserve selector screenshot failures, underlying input-error causes and resource-close errors.

- Drain macOS CoreText autoreleased objects at the Rust/C rendering boundary, preventing per-request native memory growth in long-running Blitz renderers.
- Recreate a disconnected Chromium browser for a new request without replaying a failed page. Health checks report runtime engine failures with HTTP 503 and return to HTTP 200 after recovery.
