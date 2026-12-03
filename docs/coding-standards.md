# htmlrender coding standards

[简体中文](coding-standards.zh-CN.md)

This page owns coding and review rules for Go, the native bridge, scripts and comments. Update the [development guide](development.md) and checks when rules change. The [architecture map](../ARCHITECTURE.md) owns modules and dependencies.

The common rules come from [AlonaBot e40045a](https://github.com/AlonaBot/AlonaBot/blob/e40045a228aa5ccfb9e47915e47a8572434fe5a8/docs/coding-standards.md), adapted to this rendering library. This page and the repository skills are self-contained; the external link records provenance. Future rule changes are reviewed and maintained here.

## Style and naming

- Follow the Google Go [Style Guide](https://google.github.io/styleguide/go/), [Style Decisions](https://google.github.io/styleguide/go/decisions) and [Best Practices](https://google.github.io/styleguide/go/best-practices). Use the declared Go toolchain and `gofmt`. Write code readable by engineers with basic Go knowledge.
- Call the product and main package `htmlrender`, and the command `h2i`. Define a new concept's role before naming it.
- Use only the following domain terms, consistently across code, comments and documentation:
  - **Engine**: a rendering implementation that lays out HTML and returns an image (Blitz, Chromium); the Go interface is `Engine`. Avoid: backend.
  - **EngineName**: the name callers select and the Renderer registers, such as `htmlrender.Blitz`. Avoid: bare `string` engine names.
  - **Renderer**: the shared entry point that registers engines, schedules requests and crops and encodes uniformly.
  - **Request**: the caller's HTML or Markdown, assets and `Options`; **Result**: the encoded image bytes, physical pixel size and actual engine.
  - **Page**: the engine input after the Renderer converts Markdown, fills defaults and validates. Avoid: document.
  - **Concurrency**: how many renders one engine may run in parallel, and how many engine instances the Renderer creates for it. Avoid: worker, slot.
  - **Assets**: fonts, CSS and images sent with a request and loaded by relative path.
  - **Viewport**: the page layout area in CSS pixels; output images use physical pixels, and the two never share a field name.
- Use concrete role names. Avoid `Kind`, generic discriminator `Type`, `Info`, `Data`, `Item`, `Object`, `Manager`, `Helper`, `Util`, `Common`, `Misc` and `Impl`. Use short lowercase nouns for packages.
- Spell out fields, exported identifiers and names with large scopes, such as `ImageBytes`, `DeviceScaleFactor` and `RuntimeDirectory`. Keep initialisms such as `ID`, `URL` and `HTTP` uppercase. Short-lived locals may use Go conventions such as `ctx`, `err`, `ok`, `i` and `req`; keep receivers short and consistent.
- Third-party APIs and C ABI names/layout follow their own contracts. HTTP JSON fields use the snake case of their Go field names, with a unit suffix where needed, such as `resource_timeout_ms`. Go-specific naming and package documentation apply to Go; the bridge and scripts follow the common error, comment and ownership rules here.

## Ownership and dependencies

- Keep types, methods, validation and dedicated constants with their semantic owner. Organize files by operations such as resources, Markdown, rendering and encoding. Follow the architecture's dependency directions.
- Implementations own connections, mutexes, channels, engine instances and lifecycle state. Split files according to operations, ownership and how callers use the code.
- Prefer the standard library, existing concrete types and small interfaces at real consumer boundaries. Explain the need and alternatives and obtain maintainer approval before adding dependencies.
- Keep engineering and deployment entry points and the main `htmlrender` package at the root; other Go implementations live under `client`, `server`, `engine`, `internal`, `cmd`, `tests` or `scripts`. `cmd/h2i` parses arguments, handles input/output and assembles dependencies; implementations own rendering and service state.

## Validation, errors and resources

- Validate at trust boundaries: HTTP/library requests, configuration, filesystems, the C ABI and external responses. Internal callers follow existing types and preconditions.
- Put `context.Context` first where cancellation applies and propagate it. Give every goroutine, connection, lock, temporary server and native allocation an owner and an end path.
- Preserve causes with `%w`, `Unwrap` and `errors.Join`. Preserve complete cause text across the C ABI. Return partial results with errors and handle actual close failures at the layer that owns them.
- Service logs use `slog` package functions and the default Logger. Each message identifies the component, action, result and cause; structured fields support searching. Keep credentials on their existing protected paths.
- Limits, truncation, timeouts, retries, defaults and fallbacks need an existing contract or reproducible failure, and belong with their executing owner.
- Name meaningful dimensions, quality values, deadlines, exit codes, states, filenames and protocol values. Define each contract value once. Plain 0/1 values without business meaning, standard-library conventions and test expectations may remain literals.
- Update all callers, examples, tests and docs when internal signatures, public fields or semantics change. Record version impact for published APIs and persisted formats and preserve existing data meaning.

## Language and comments

- Logs, errors, CLI output and test failures use English. Error text starts lowercase and omits the final period. Code comments, repository skills and internal maintenance notes use Simplified Chinese. Keep public usage and development guides bilingual.
- Each production Go package has one package comment immediately before `package`, starting with `Package name` and its responsibility. Command documentation starts with the command name. Multi-file packages link major entry points and explain resource lifetimes.
- Document exported types, functions, methods, constants and variables starting with the identifier followed by an action or guarantee. Explain relevant side effects, errors, cancellation, concurrency and zero values.
- Field comments add units, optional/zero-value meaning, locking and ownership that names and types cannot convey. Comment private functions when preconditions, order or tradeoffs need explanation.
- Label distinct function stages with `// 1. ...`, `// 2. ...`, beside the stage they explain. State its purpose or ordering reason. Keep simple forwarding functions and getters direct. Number from 1 and increase by one; a branch or callback that starts its own sequence restarts at 1, or a callback may continue the outer numbering.
- Separate statement groups that do different things with one blank line. A comment sits directly on the code it introduces, with one blank line before it except when the previous line ends with `{`, `(` or a label colon. A large group of top-level declarations with one purpose may be wrapped in `//region <summary>` … `//endregion`, with a blank line between a marker and any doc comment or declaration; functions use step comments rather than regions. The pre-commit hook and CI run Core's [comment check](https://github.com/AlonaBot/AlonaBot/blob/main/scripts/commentcheck/main.go) on numbering, step-comment spacing and doc-comment wording.
- Explain channel handoffs, lock ordering, native thread affinity and atomic counter ordering. Describe complex lifecycles at the type or package level first.
- Comments describe current behavior, limits and reasons. Write temporary tradeoffs as `shortcut: <limit>, <replacement condition>`, with a concrete condition.
- Preserve build tags, cgo, embed/generation directives, shebangs and Docker parser directives. After required directives, give workflows, scripts and configuration a one-line Chinese purpose comment. Preserve generated content and third-party licenses.

## Tests and review

- Keep long-lived Go behavior tests under `tests/integration`, exercising collaborators through public entry points. Reuse the Chinese card and assets. Ordinary HTTP boundary tests may use synthetic pixels; real-engine acceptance uses Blitz/Chromium.
- Preserve CLI token-help assertions and existing native size-boundary checks. Keep unit tests, exhaustive checks and one-off Go probes in ignored `*_local_test.go` files; other temporary checks live in `tmp/test/`.
- New committed tests cover a main path or an actual failure. Combine related scenarios; explain the need for multiple tests and added test lines in the PR.
- Tools check formatting, full-repository golangci-lint, builds and existing tests. Reviewers check naming, comments, dependency direction, trust boundaries and test scope.
- Run relevant race checks for concurrency, cancellation and lifecycle changes. Cross-module work receives independent review of both behavior contracts and these standards.
- Repeat or expand passing checks only after a change, failure or unresolved concern. Report actual commands, platforms, outcomes and acceptance gaps, distinguishing synthetic pixels, real engines and real containers.
