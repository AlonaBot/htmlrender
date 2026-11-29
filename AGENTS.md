# htmlrender 开发入口

本仓提供 HTML 渲染库与服务。按任务读取以下权威资料；修改入口或职责时同步维护链接。

| 任务 | 先读 | 完成检查 |
| --- | --- | --- |
| Go 实现、包移动、公开 SDK | [架构](ARCHITECTURE.md)、[编码规范](docs/coding-standards.zh-CN.md)、受影响代码及调用方 | 所有者、导入路径和错误语义一致 |
| 新增或修改 Go 注释 | [注释技能](.agents/skills/htmlrender-code-commenting/SKILL.md) | 包文档、导出声明、字段与阶段说明符合实际行为 |
| 环境、验证、CI 或诊断 | [开发指南](docs/development.zh-CN.md) | 运行匹配改动的检查，记录实际平台、结果和缺口 |
| Docker、Compose 或服务运行 | [部署指南](docs/deployment.zh-CN.md) | 构建镜像，运行成功与失败请求，清理测试实例 |
| 用户用法、模板与 AlonaBot 接入 | [文档索引](docs/index.md)、[README](README.zh-CN.md)、[模板指南](docs/templates.zh-CN.md)、[接入指南](docs/alonabot.zh-CN.md) | 公共中英文说明与实际入口一致 |
| 对外行为、命名或发布说明 | [Changelog](CHANGELOG.md)、[贡献指南](CONTRIBUTING.zh-CN.md) | 记录使用影响、迁移方法与真实验证 |

根目录工程文件、检查与授权约定见开发指南；专用技能在本仓提供完整规则，干净检出可直接读取。
