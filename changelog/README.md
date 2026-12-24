# Changelog

Version directories contain `en.md` and `zh-CN.md`. Add user-visible changes to `unreleased/`; move them into `v<SemVer>/` when preparing a release. Keep entries under Added, Changed, Deprecated, Removed, Fixed or Security, omitting empty sections. Put linked PR numbers in parentheses at the end of the relevant entry, before the final punctuation.

Write each entry as a complete sentence. Start with what users or developers can do, or what works differently. Use API names when they help readers find the change; keep implementation details in the source PR. If a change requires readers to update code, a command or configuration, say who needs to act and what to do in that entry.

Each `v<SemVer>/{en,zh-CN}.md` file contains one [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) version section headed by `## [<SemVer>] - YYYY-MM-DD`, using the actual release date, with `###` subsections. Versions follow SemVer and tags use the `v` prefix required by Go modules.

Before pushing a stable `vX.Y.Z` tag, set `Version` in [`render.go`](../render.go) to `X.Y.Z`. The [image workflow](../.github/workflows/release.yml) checks `h2i version`, publishes `ghcr.io/alonabot/htmlrender` as `X.Y.Z` and `latest` for Linux amd64 and arm64, then tests anonymous pulls. On first publication, make the package public and rerun any failed smoke jobs.

The GitHub Release body contains the English text followed by the Simplified Chinese text, with each version heading replaced by `## English` and `## 简体中文`; the Release title supplies the version. When correcting published notes, update the repository first and regenerate the Release body from the merged text.

[简体中文](README.zh-CN.md) · [v0.2.1](v0.2.1/en.md) · [v0.2.0](v0.2.0/en.md) · [v0.1.0](v0.1.0/en.md)
