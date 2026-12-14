# Deploy htmlrender

[简体中文](deployment.zh-CN.md)

This guide owns Docker, Compose, runtime state and deployment boundaries. Update it and run the development guide's container check when image configuration, arguments, storage or health behavior changes.

## Use the published image

In an empty directory, download just the Compose file. Create `.env` beside it and set `HTMLRENDER_TOKEN` to a secret you manage. Compose selects the Linux amd64 or arm64 image for your host.

```fish
curl -fLO https://raw.githubusercontent.com/AlonaBot/htmlrender/main/docker-compose.yml
docker compose pull
docker compose up -d
```

To pull the image directly, run `docker pull ghcr.io/alonabot/htmlrender:latest`. To pin a release, replace `latest` in `image:` with the published version without the leading `v` (`vX.Y.Z` → `X.Y.Z`). To upgrade, pull again and run `docker compose up -d`.

## Build locally with Compose

From the repository root:

```fish
cp .env.example .env
# Set your own HTMLRENDER_TOKEN in .env.
docker compose up --build --wait
curl --fail http://127.0.0.1:8999/healthz
```

The service publishes host port `127.0.0.1:8999`. Send `Authorization: Bearer <token>` when a token is configured. An empty token preserves local unauthenticated use; configure credentials and a private network or HTTPS reverse proxy for shared access.

The Dockerfile builds with the project's Go/Rust versions. The runtime image includes Chromium and Chinese fonts and runs as the `htmlrender` user. The `htmlrender-data` volume mounts at `/var/lib/htmlrender`, and `runtime` inside it owns instance state.

```fish
docker compose logs htmlrender
docker compose down
```

`down` keeps the volume. `down --volumes` deletes that project's stored data and is appropriate for the isolated development test. Rebuild an updated image with `up --build --wait`.

## Run the image directly

```fish
docker build -t htmlrender:local .
docker run --rm --init -p 127.0.0.1:8999:8999 \
    -e HTMLRENDER_TOKEN \
    -v htmlrender-data:/var/lib/htmlrender htmlrender:local
```

The default command is `h2i serve`, listening on container address `0.0.0.0:8999`. Select either engine with a request's `engine`. When overriding the command, retain the runtime and browser arguments you need; see `h2i help`.

## Call and inspect the service

`POST /v1/render` accepts the Go SDK request fields and returns image bytes. Send images, CSS and fonts in `Assets` rather than relying on files on the caller's host. See the [README](../README.md) for calls and the [development guide](development.md) for real container checks through both engines.

`/healthz` returns instance and engine state, using HTTP 503 when an engine fails initialization or reports a runtime fault. A new request recreates an exited Chromium browser; a page that fails in flight retains its error without replay. Health returns to HTTP 200 after recovery. Read complete response errors and service logs for render failures.

`GET /healthz` includes top-level `"capabilities":["restricted"]` when `chromium` is registered and an empty array otherwise. Core should submit model content only after HTTP 200 with that capability. The trusted caller must set `engine: "chromium"` and `restricted: true`. Stop if the capability is missing or rendering fails; never retry in ordinary mode.

Restricted HTML and Markdown disable page scripts and block external resources. Use inline `data:` URLs for images and fonts. Blitz, nonempty `base_url` and nonempty `assets` are rejected. The service still accepts ordinary requests, so keep credentials with trusted callers.

## Runtime boundaries

Chromium has no usable process sandbox in the default Docker environment. The image's dedicated launcher explicitly passes `--no-sandbox`; the outer container, mounts and network configuration provide this image's runtime isolation. Callers must be trusted.

Chromium can run page scripts. Both engines can load resources available to the rendering account. Use trusted callers, mount only the state, fonts and resources needed by the renderer, and control network access for the deployment. Store each business plugin's token as a secret in its own configuration.

Closing an SDK client leaves the shared service running. SIGTERM makes the CLI wait for admitted tasks and close its engines. Compose uses an init process for browser child processes. Use a separate project and synthetic data for verification, then stop the test instance.
