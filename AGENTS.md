# htmlrender 开发入口

本仓维护 HTML／Markdown 渲染库、HTTP 服务、CLI 与 Rust/C 桥接。按任务读取下列权威资料；变更入口或职责时同步引用。

## 硬规则

- 校验放在信任边界，错误保留原因；资源与状态由明确的所有者释放。
- 新依赖先说明必要性与替代方案，取得维护者明确同意。
- 代码注释、仓库技能与 commit message 使用简体中文；日志、错误、CLI 与测试失败消息使用英文。公共指南中英同步。
- 修改内部签名或公开字段时同步全部调用方；遵循架构允许的依赖方向。
- Git 写操作使用独立 worktree；commit、push、PR、merge 和发布按本次明确授权执行。
- 个人 ADR、spec、goal、计划、凭据与临时测试留在本机；公共文档与技能在干净检出中可直接读取。

## 按任务读取

| 任务 | 先读 | 完成检查 |
| --- | --- | --- |
| 实现、诊断、重构 Go 或原生桥接 | [开发技能](.agents/skills/htmlrender-develop/SKILL.md)、[架构](ARCHITECTURE.md)、[编码规范](docs/coding-standards.zh-CN.md) | 所有者、调用方与错误语义完整，全量 lint 通过 |
| 新增或修改注释 | [注释技能](.agents/skills/htmlrender-code-commenting/SKILL.md) | 包文档、导出声明、字段与阶段说明符合现状 |
| 选择测试、复现或验证 | [测试技能](.agents/skills/htmlrender-test/SKILL.md)、[开发指南](docs/development.zh-CN.md) | 验证范围对应风险，记录实际平台与结果 |
| 审查工作区、commit 或 PR | [审查技能](.agents/skills/htmlrender-review/SKILL.md) | 行为与规范两轴，问题有位置、影响与修复方案 |
| 准备 PR 或诊断 Actions | [PR 技能](.agents/skills/htmlrender-pr/SKILL.md)、[贡献指南](CONTRIBUTING.zh-CN.md) | 模板、标题与当前 head 检查一致 |
| 修改文档、AGENTS、CLAUDE 或技能 | [文档技能](.agents/skills/htmlrender-docs/SKILL.md) | 权威单一、相对链接有效、公共指南中英同步 |
| Docker、Compose 或服务运行 | [部署指南](docs/deployment.zh-CN.md)、[开发指南](docs/development.zh-CN.md) | 隔离实例验证双引擎成功与失败请求 |
| 用户用法、模板与 AlonaBot 接入 | [文档索引](docs/index.md)、[README](README.zh-CN.md)、[模板](docs/templates.zh-CN.md)、[接入](docs/alonabot.zh-CN.md) | 用法、示例与实际公开入口一致 |

规则以编码规范为准，工具、环境和 CI 由开发指南维护；`CLAUDE.md` 引用本页。
