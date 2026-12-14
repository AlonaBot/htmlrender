## [0.2.0] - 2026-12-14

### Added

- Callers can set `restricted: true` in Go or HTTP requests to render untrusted HTML and Markdown in Chromium with page scripts and every external resource blocked; only inline `data:` images and fonts load. Restricted requests reject `base_url` and `assets`, Blitz rejects them, and `GET /healthz` lists `restricted` in `capabilities` when Chromium is available ([#10](https://github.com/AlonaBot/htmlrender/pull/10)).
- You can deploy htmlrender on Linux amd64 or arm64 from the published `ghcr.io/alonabot/htmlrender` image: download `docker-compose.yml` alone and run `docker compose up -d`. In a source checkout, run `docker compose up --build` to build locally ([#9](https://github.com/AlonaBot/htmlrender/pull/9)).
