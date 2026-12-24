## [0.2.1] - 2026-12-24

### Fixed

- `GET /healthz` from `h2i serve` and the official image now returns `capabilities`. The field was missing, so Core treated the service as lacking restricted rendering ([#13](https://github.com/AlonaBot/htmlrender/pull/13)).
- Chromium no longer intermittently fails with `HTTP 404 for ` and an empty URL when a page icon is missing ([#14](https://github.com/AlonaBot/htmlrender/pull/14)).

### Security

- The official image is built with Go 1.27.5, which includes upstream security fixes in the standard library.
