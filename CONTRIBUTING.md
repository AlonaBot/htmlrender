# Contribute to htmlrender

[简体中文](CONTRIBUTING.zh-CN.md)

See the [development guide](docs/development.md) for setup, checks and diagnosis, the [coding standards](docs/coding-standards.md) for Go and comment rules, and the [architecture map](ARCHITECTURE.md) for package ownership. These routes adapt AlonaBot standards and checks to this rendering library.

Read the current diff, callers and public contract before editing. Update both public translations and add an entry under `changelog/unreleased/` when usage changes. Preserve native lockfiles, source notices and licenses. Obtain maintainer approval before adding dependencies.

Select `make vet`, `make lint`, `make test` and `make integration` for the affected behavior. Container changes require an image build and requests through both engines; prerequisites and exact commands live in the development guide.

Use a `type/scope: summary` PR title. Type is one of `feat`, `fix`, `docs`, `refactor`, `test`, `ci`, `build`, `chore`, `perf` or `revert`; scope uses lowercase letters, digits and hyphens between words. Use the [PR template](.github/PULL_REQUEST_TEMPLATE.md) to explain the problem, resulting behavior, compatibility, actual validation and remaining gaps. Use synthetic reproduction data and keep credentials local. Commit, push, merge, tag and publish only within the user's explicit authorization.

CI checks the title, required sections and confirmations. The repository gate keeps personal maintenance files, temporary tests and credentials local; public skills remain usable in a clean checkout. Cross-module changes receive independent behavior and standards review. State review coverage and added test lines in PR verification.
