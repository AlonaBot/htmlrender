# 文档地图

本文维护任务入口。新增、移动或删除工程文档时更新本页与 [AGENTS](../AGENTS.md)。

| 要做的事 | 权威资料 |
| --- | --- |
| 第一次调用渲染库或服务 | [中文使用指南](../README.zh-CN.md)、[English](../README.md) |
| 用自己的 HTML、模板、CSS 和图片生成卡片 | [中文模板指南](templates.zh-CN.md)、[English](templates.md) |
| 判断模块归属、包依赖与状态所有者 | [架构](../ARCHITECTURE.md) |
| 写 Go 代码、字段和注释 | [中文编码规范](coding-standards.zh-CN.md)、[English](coding-standards.md)、[注释技能](../.agents/skills/htmlrender-code-commenting/SKILL.md) |
| 本机开发、检查、失败复现与 Git 交付 | [中文开发指南](development.zh-CN.md)、[English](development.md) |
| 用 Docker 或 Compose 启动服务 | [中文部署指南](deployment.zh-CN.md)、[English](deployment.md) |
| 从 AlonaBot 业务插件直连渲染服务 | [中文接入指南](alonabot.zh-CN.md)、[English](alonabot.md) |
| 更新 Rust 依赖或处理原生链接 | [中文原生构建](../native/README.zh-CN.md)、[English](../native/README.md) |
| 提交贡献与查看兼容性变化 | [中文贡献指南](../CONTRIBUTING.zh-CN.md)、[English](../CONTRIBUTING.md)、[更新日志](../changelog/README.zh-CN.md) |

设计理由、接口语义、失败诊断和信任边界分别由架构、README、开发及部署指南维护。工具与版本以 `go.mod`、`Cargo.lock`、命令帮助与 CI 为源；个人 ADR、spec、goal 与计划留在本机维护区。
