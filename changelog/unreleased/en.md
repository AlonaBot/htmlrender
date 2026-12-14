# Unreleased

### Added

- You can deploy htmlrender on Linux amd64 or arm64 with just `docker-compose.yml` and `docker compose up -d` using the published GHCR image.
- Go and HTTP callers can set `restricted: true` to render HTML and Markdown in Chromium with page scripts and external resources disabled. `/healthz` advertises the `restricted` capability. Blitz rejects restricted requests.
