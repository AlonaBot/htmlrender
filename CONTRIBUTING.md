# Contribute to htmlrender

[简体中文](CONTRIBUTING.zh-CN.md)

See the [development guide](docs/development.md) for setup, checks and diagnosis, the [coding standards](docs/coding-standards.zh-CN.md) for Go and comment rules, and the [architecture map](ARCHITECTURE.md) for package ownership. These routes adapt the AlonaBot plugin template's contribution workflow.

Read the current diff, callers and public contract before editing. Update both public translations and the Changelog when usage changes. Preserve native lockfiles, source notices and licenses. Obtain maintainer approval before adding dependencies.

Select `make check`, `make test` and `make integration` for the affected behavior. Container changes require an image build and requests through both engines; prerequisites and exact commands live in the development guide.

Use the [PR template](.github/PULL_REQUEST_TEMPLATE.md) to explain the problem, resulting behavior, compatibility, actual validation and remaining gaps. Use synthetic reproduction data and keep credentials local. Commit, push, merge, tag and publish only within the user's explicit authorization.
