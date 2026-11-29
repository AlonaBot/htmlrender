# 参与 htmlrender 开发

[English](CONTRIBUTING.md)

环境、命令与失败复现见[开发指南](docs/development.zh-CN.md)，代码与注释按[编码规范](docs/coding-standards.zh-CN.md)审查，模块归属见[架构](ARCHITECTURE.md)。这套入口沿用 AlonaBot 插件模板的贡献和验证流程。

修改前核对当前 diff、调用方与公开契约。用户用法变化同步中英文指南及 Changelog；原生依赖升级保留锁文件、来源与许可证。新增依赖先取得维护者批准。

按改动范围运行 `make check`、`make test`、`make integration`；容器修改构建镜像并验证两个引擎。具体前置条件和命令由开发指南维护。

PR 说明问题、结果、兼容性变化、实际验证与剩余缺口，使用[PR 模板](.github/PULL_REQUEST_TEMPLATE.md)。复现材料使用合成数据，凭据和真实用户数据留在本机。提交、推送、合并、标签与发布按本次明确授权执行。
