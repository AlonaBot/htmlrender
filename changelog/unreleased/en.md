# Unreleased

### Fixed

- Chromium no longer intermittently fails with `HTTP 404 for ` and an empty URL when a page icon is missing.
- `GET /healthz` from `h2i serve` and the official image now returns `capabilities`. The field was missing, so Core treated the service as lacking restricted rendering.
