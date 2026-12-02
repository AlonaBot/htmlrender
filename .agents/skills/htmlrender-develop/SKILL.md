---
name: htmlrender-develop
description: 实现、诊断或重构 htmlrender 的 Go、Rust/C 桥接时使用；按所有者完成调用方、资源与文档修改。
---

# 开发 htmlrender

先读[架构](../../../ARCHITECTURE.md)、[编码规范](../../../docs/coding-standards.zh-CN.md)、受影响实现、调用方、已有测试与当前 diff，明确输入、可观察结果和完成条件。Git 写操作在独立 worktree 中进行。

1. 按架构确定语义所有者和允许的依赖边。Bug 从输入与首个实际失败追到责任层；行为冲突按需求与现行契约判断。
2. 优先现有具体类型、标准库和真实消费边界的小接口，按编码规范处理命名、校验、常量、错误链与资源生命周期。新依赖先说明必要性与替代方案并取得批准。
3. 公开字段、内部签名或语义变化同步全部调用方、测试、示例与文档。原生修改同时核对 C ABI、OS 线程、指针所有权、资源结算与静态库重链接；构建见[原生指南](../../../native/README.zh-CN.md)。
4. 按[注释技能](../htmlrender-code-commenting/SKILL.md)写当前职责与阶段说明；按[测试技能](../htmlrender-test/SKILL.md)选择证据。跨模块变更按[审查技能](../htmlrender-review/SKILL.md)独立审查。

完成条件：必要调用方和文档已同步、全量 lint 与相关行为验证通过，交付列出实际结果与剩余缺口。PR 使用[PR 技能](../htmlrender-pr/SKILL.md)，Git 操作遵循本次授权。
