---
name: htmlrender-docs
description: 修改 htmlrender 文档、AGENTS、CLAUDE 或仓库技能时使用；维护单一权威、自包含相对引用和中英同步。
---

# 维护 htmlrender 文档与技能

先读取受影响实现、工具或工作流，在现有权威位置更新规则：

| 内容 | 所有者 |
| --- | --- |
| 模块、依赖与资源归属 | [架构](../../../ARCHITECTURE.md) |
| 风格、命名、注释与测试提交 | [编码规范](../../../docs/coding-standards.zh-CN.md) |
| 环境、命令、验证、诊断与 CI | [开发指南](../../../docs/development.zh-CN.md) |
| 库与服务使用 | [README](../../../README.zh-CN.md)、[模板](../../../docs/templates.zh-CN.md)、[接入](../../../docs/alonabot.zh-CN.md) |
| 容器与服务部署 | [部署](../../../docs/deployment.zh-CN.md) |
| ABI 构建、依赖来源与重链接 | [原生构建](../../../native/README.zh-CN.md) |
| 贡献与版本变化 | [贡献指南](../../../CONTRIBUTING.zh-CN.md)、[更新日志](../../../changelog/README.zh-CN.md) |
| 代理路由 | [AGENTS](../../../AGENTS.md)，CLAUDE 保持薄引用 |

规则只维护一份权威，任务技能写执行步骤并引用它。技能名与目录一致，description 写实际触发条件；仓内链接使用干净检出可读取的相对路径。外部来源固定到已核对版本，仓内材料保持自包含。

代码注释、技能和内部说明使用简体中文，公共指南中英同步。保留事实、版本、单位、状态和验证条件；工作流中的配置与真实运行结果分别描述。个人 ADR、spec、goal 和计划留在本机。

完成条件：`git diff --check` 通过，技能 frontmatter、相对路径、锚点与中英内容有效，说明与实际实现一致。交付直接写在回复或 PR 中。
