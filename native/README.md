# Build the Blitz bridge

The HTTP client and Chromium backend build with ordinary Go tooling. Applications importing `backend/blitz` link the Rust static archive explicitly.

```fish
make native
set -x CGO_LDFLAGS "$PWD/native/blitz-c/target/release/libblitz.a"
go build -o /tmp/htmlrender-embedded ./examples/embedded
```

For another Go module, run `make native` in a writable source checkout of this repository, then set `CGO_LDFLAGS` to that archive's absolute path when building the application. The Go module cache supplies the headers and Go sources; the native build stays in the writable checkout. `make build` and `make demo` remove an existing output when the archive is newer, so Go relinks while retaining compiled package caches. For another application after a Rust-only change, remove its executable and rebuild it. Use `go test -count=1` to relink and rerun native tests; use a built executable during native development because `go run` can reuse a cached executable.

Use Rust 1.91+, a C compiler, and Go 1.27+. Linux linking requires Fontconfig development files. The supported checks use macOS arm64 and Linux amd64. The CLI's local service control uses Unix sockets on macOS/Linux.

The bridge is reduced from xo/blitz-c revision `e60aa39a95e8465817926550de5eb21afe531f28`; the Go binding comes from xo/blitz v0.5.0. Their licenses are retained in their directories. The bridge exposes context management, HTML rendering, RGBA ownership, render options, and error retrieval. Markdown conversion and image encoding use the shared Go implementation. On upgrade, recheck resource failures, timeouts, long-image size errors, fractional DPR rounding, and selector bounds.

Rust dependencies are fixed by `Cargo.lock`; build with `--locked --no-default-features --features tls-ring`. The CPU renderer's physical image limit is 65408×65532; oversized output returns an error. PNG encoding and manual clips are handled by Go.

Blitz crates are fetched directly from the upstream Git revision in `native/blitz-c/Cargo.toml`. The bridge settles only after in-flight work and delivered messages are consumed and layout starts no new requests. Resource fetch failures retain their URLs and causes. Decoding follows upstream Blitz behavior: invalid image bytes can produce a successful render with the image omitted. Chromium reports image decoding failures.
