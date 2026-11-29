# syntax=docker/dockerfile:1
# 构建 Go/Rust 渲染服务，并在包含 Chromium 与中文字体的镜像中运行。
ARG GO_VERSION=1.27.3
ARG RUST_VERSION=1.95.0

FROM golang:${GO_VERSION}-bookworm AS go-toolchain

FROM rust:${RUST_VERSION}-bookworm AS build
COPY --from=go-toolchain /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:${PATH}"
RUN apt-get update \
    && apt-get install -y --no-install-recommends libfontconfig1-dev \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/root/go/pkg/mod go mod download
COPY native/blitz-c/ native/blitz-c/
RUN --mount=type=cache,target=/usr/local/cargo/registry \
    --mount=type=cache,target=/usr/local/cargo/git \
    --mount=type=cache,target=/src/native/blitz-c/target \
    cargo build --manifest-path native/blitz-c/Cargo.toml --release --locked --no-default-features --features tls-ring \
    && mkdir -p /out \
    && cp native/blitz-c/target/release/libblitz.a /out/libblitz.a
COPY . .
RUN --mount=type=cache,target=/root/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_LDFLAGS=/out/libblitz.a go build -o /out/htmlrender ./cmd/htmlrender

FROM debian:bookworm-slim AS runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates chromium curl fonts-noto-cjk libfontconfig1 \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --uid 10001 --create-home --shell /usr/sbin/nologin htmlrender \
    && mkdir -p /var/lib/htmlrender \
    && chown htmlrender:htmlrender /var/lib/htmlrender
COPY --from=build /out/htmlrender /usr/local/bin/htmlrender
COPY --chmod=755 scripts/chromium-container.sh /usr/local/bin/htmlrender-chromium
USER htmlrender
WORKDIR /var/lib/htmlrender
EXPOSE 8999
HEALTHCHECK CMD curl --fail --silent http://127.0.0.1:8999/healthz >/dev/null || exit 1
ENTRYPOINT ["htmlrender"]
CMD ["serve", "--listen", "0.0.0.0:8999", "--runtime-dir", "/var/lib/htmlrender/runtime", "--data-dir", "/var/lib/htmlrender/images", "--chrome", "/usr/local/bin/htmlrender-chromium"]
