# 参与 htmlrender 开发

[English](CONTRIBUTING.md)

环境、命令与失败复现见[开发指南](docs/development.zh-CN.md)，代码与注释按[编码规范](docs/coding-standards.zh-CN.md)审查，模块归属见[架构](ARCHITECTURE.md)。通用规范与检查沿用 AlonaBot，并按渲染库职责维护。

修改前核对当前 diff、调用方与公开契约。用户用法变化同步中英文指南，并在 `changelog/unreleased/` 记录条目；原生依赖升级保留锁文件、来源与许可证。新增依赖先取得维护者批准。

按改动范围运行 `make vet`、`make lint`、`make test`、`make integration`；容器修改构建镜像并验证两个引擎。具体前置条件和命令由开发指南维护。

PR 标题使用 `type/scope: 摘要`；type 取 `feat`、`fix`、`docs`、`refactor`、`test`、`ci`、`build`、`chore`、`perf` 或 `revert`，scope 使用小写字母、数字及单词间连字符。说明问题、结果、兼容性变化、实际验证与剩余缺口，使用[PR 模板](.github/PULL_REQUEST_TEMPLATE.md)。复现材料使用合成数据，凭据和真实用户数据留在本机。提交、推送、合并、标签与发布按本次明确授权执行。

CI 校验标题、必填段落和确认清单。仓库门禁要求个人维护资料、临时测试和凭据留在本机；公共技能在干净检出中可直接读取。跨模块修改独立审查行为与规范，PR 验证段列出审查覆盖和测试新增行数。
