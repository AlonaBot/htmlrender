# Unreleased

### Fixed

- `GET /healthz` from `h2i serve` and the official image now returns `capabilities`. The field was missing, so Core treated the service as lacking restricted rendering.
