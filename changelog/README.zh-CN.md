# 更新日志

每个版本目录包含 `en.md` 与 `zh-CN.md`。日常变更写入 `unreleased/`；发行准备时整理到对应的 `v<SemVer>/`。条目说明用户可见的变化，按 Added、Changed、Deprecated、Removed、Fixed、Security 分类，省略空分类，在条目末尾用括号列出相关 PR 的编号链接，括号放在句末标点前。

每条用完整句先写用户或开发者现在能做什么、行为有何变化。能帮助读者定位时再写 API 名称；实现细节放在关联 PR。确实要改代码、命令或配置时，在对应条目写清谁需要操作、怎么做。

每份 `v<SemVer>/{en,zh-CN}.md` 采用 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 单版本格式，以 `## [<SemVer>] - YYYY-MM-DD` 和实际发行日期开头，分类使用 `###`。版本号遵循 SemVer，标签按 Go 模块要求带 `v` 前缀。

推送正式标签 `vX.Y.Z` 前，将 [`render.go`](../render.go) 的 `Version` 设为 `X.Y.Z`。[镜像工作流](../.github/workflows/release.yml) 校验 `h2i version` 后，为 Linux amd64 和 arm64 发布 `ghcr.io/alonabot/htmlrender` 的 `X.Y.Z` 与 `latest` 标签，再验证匿名拉取。首次发布时将包设为公开，并重跑因可见性失败的冒烟作业。

GitHub Release 正文按英文、简体中文顺序拼接，版本标题分别替换为 `## English`、`## 简体中文`，版本由 Release 顶部标题展示。更正已发布的说明时，先合入源文案，再用同一份内容重新生成 Release 正文。

[English](README.md) · [v0.2.1](v0.2.1/zh-CN.md) · [v0.2.0](v0.2.0/zh-CN.md) · [v0.1.0](v0.1.0/zh-CN.md)
