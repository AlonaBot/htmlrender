# Changelog

User-visible changes are recorded under Unreleased until a version is published. Entries follow [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

### Added

- Dockerfile and Docker Compose deployment with Chromium, Blitz, Chinese fonts, service health and persistent image storage.
- Repository architecture, development and deployment guides, coding standards, comment workflow and executable engineering checks.

### Changed

- **Breaking:** rename the Go package from `t2i` to `htmlrender` and move its import from `github.com/AlonaBot/htmlrender` to `github.com/AlonaBot/htmlrender/sdk/htmlrender`.
- **Breaking:** rename the CLI from `t2i` to `htmlrender`; build it with `make build` and update executable paths in service commands. The existing default local runtime directory remains compatible.
- Public clients, backends, HTTP handlers and AlonaBot integration live under `github.com/AlonaBot/htmlrender/sdk/...`. All packages share one Go module and its existing pinned dependencies.

### Removed

- Duplicate demo and example programs. Usage remains in the README; integration resources live under `tests/testdata`.
- The checked-in Blitz DOM source copy. Cargo resolves the pinned upstream dependency; image decoding follows upstream behavior described in the README.
