# Develop htmlrender

[简体中文](development.zh-CN.md)

This guide owns setup, verification, diagnosis and Git delivery. Update it when tooling, checks or runtime contracts change. Follow the [coding standards](coding-standards.md) and [architecture map](../ARCHITECTURE.md) when editing code.

## Set up the toolchain

Run commands from the repository root. Use asdf for the Go version declared in `.tool-versions`; `go.mod` declares the minimum version. The Rust bridge uses the checked-in Cargo lockfile. Native builds need a C compiler and, on Linux, Fontconfig development files. Real Chromium checks need a browser and Chinese fonts.

```fish
asdf install
make build
./bin/h2i version
```

See the [native build guide](../native/README.md) for linking and upgrades. The container provides the same Go/Rust toolchain through a multi-stage build; see [deployment](deployment.md).

## Select the relevant checks

| Change | Check |
| --- | --- |
| Docs, comments, names or package boundaries | Review content, links and callers; format Go code with `gofmt` |
| Go behavior or public SDK | `make vet`, `make lint`, `make test`, and the affected consumers |
| Engines, resources, HTTP, cancellation or lifecycle | `make integration`: local/HTTP × both engines with real rendering and race detection |
| Containers or deployment | Build and start an isolated Compose project, run the container checks below, then remove that test project |

Ordinary protocol tests use synthetic pixels; integration checks render real images. `HTMLRENDER_OUTPUT_DIR` saves the rendered images and `CHROME_BIN` selects the test browser. The root package, `client`, `server` and `engine/chromium` support `CGO_ENABLED=0`; Blitz links the native archive explicitly.

```fish
set -x HTMLRENDER_OUTPUT_DIR "$PWD/tmp/rendered"
make integration
```

Repeat or expand passing checks only after a new change, failure or unresolved concern. Keep temporary unit tests and experiments in ignored `*_local_test.go` files or `tmp/test/`.

## Check the repository and static analysis

The root [`.pre-commit-config.yaml`](../.pre-commit-config.yaml) runs `gofmt -w` and Core's [comment check](https://github.com/AlonaBot/AlonaBot/blob/v0.6.0-dev.0/scripts/commentcheck/main.go) on staged Go files at commit time (`-fix` corrects blank lines around step comments and reports numbering and doc-comment wording problems), then `golangci-lint run`. After installing [pre-commit](https://pre-commit.com/) and golangci-lint, run `pre-commit install` once in the repository root. When a hook modifies files the commit stops; review the changes, stage them and commit again. CI runs the same checks.

```fish
bash scripts/check-repository.sh
git diff --check
gofmt -l *.go client cmd engine internal server tests
make lint
```

`make lint` builds the native archive, then runs golangci-lint v2.15.0 with the standard rules over all ordinary, integration and container-tagged Go files. CI uses the same version and rules for existing and new code. Reuse installed tools; obtain approval under the dependency policy before installing a new tool.

The repository gate rejects personal maintenance files, runtime data, temporary tests and credentials. Keep `*_local_test.go`, `tmp/` and similar material local. Public skills live in `.agents/skills/*/SKILL.md`; credential examples use `.env.example`. `scripts/check-repository.sh` owns the path rules.

## Check the container

Use a separate Compose project and a synthetic token. The example needs port 8999 free; choose a separate test port configuration when an existing service uses it.

```fish
set -x HTMLRENDER_TOKEN container-integration-token
docker compose -p htmlrender-smoke up --build --wait
env CGO_ENABLED=0 HTMLRENDER_TEST_ENDPOINT=http://127.0.0.1:8999 \
    go test -count=1 -tags container -run TestContainerRendering ./tests/integration
docker compose -p htmlrender-smoke down --volumes
```

The check sends the same Chinese card and resources through both engines, decodes the PNGs, checks dimensions, and checks the HTTP status and cause for an invalid engine. Remove only the test project and its volume. Normal data-preserving shutdown is documented in deployment.

## Diagnose a result

Use the README card command for a representative success. A request passes through validation, waiting for an idle engine instance, request resources, engine rendering and encoding. HTTP errors retain their status and complete body; renderer errors preserve their causes.

- `401`: compare the client's token with the service configuration. Health remains public; omit real credentials from shared diagnostics.
- `400` with `unknown engine`: the request reached renderer validation; select `blitz` or `chromium`.
- Resource errors: inspect the reported URL and the rendering host's network or the `Assets` relative paths.
- Stale behavior after a Rust change: use `make build` to relink and `-count=1` for native tests, as explained in the native guide.
- Chromium startup errors: inspect the complete startup error and `docker compose logs htmlrender`, browser paths and container settings.
- `address already in use`: identify the listener and select isolated runtime state and a separate listen address for the test.

The `Rendering and integration` workflow checks repository file scope, Git whitespace, all Go formatting, `go vet`, full-repository golangci-lint, and pure-Go builds and tests. The native build, real rendering and container checks run only for releases and manual runs, which upload render images. `PR metadata` checks the title, description sections and confirmations using only PR metadata. Workflow configuration defines the automation; actual results belong to the matching head in Actions. Required merge gates depend on repository settings.

## Deliver changes

Start from current `origin/main` in an isolated worktree and preserve existing changes. Commit, push, merge, tag and publish within the user's explicit authorization. Deliver product changes with the affected public documentation, actual commands, platforms, results and acceptance-relevant gaps. Update both public translations and add an entry under `changelog/unreleased/` when usage changes.
