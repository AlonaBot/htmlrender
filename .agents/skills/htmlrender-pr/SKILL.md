---
name: htmlrender-pr
description: 准备、创建或更新 htmlrender PR，或诊断 GitHub Actions 时使用；核对授权、标题模板和当前 head 的真实检查结果。
---

# 交付 htmlrender PR

先核对仓库、base、head、独立 worktree 和最终 diff。流程见[贡献指南](../../../CONTRIBUTING.zh-CN.md)，检查以[工作流](../../../.github/workflows)为准。commit、push、PR、merge、tag 和发布分别遵循本次授权。

标题使用 `type/scope: 摘要`，type 取 `feat`、`fix`、`docs`、`refactor`、`test`、`ci`、`build`、`chore`、`perf` 或 `revert`，scope 使用小写字母、数字及单词间连字符。按[PR 模板](../../../.github/PULL_REQUEST_TEMPLATE.md)填写变更、验证和风险，确认项按实际情况勾选。

有授权后用已认证的 `gh` 创建或更新 PR，再读取当前 head 的检查：

```fish
gh pr checks PR_NUMBER --repo AlonaBot/htmlrender
gh run view RUN_ID --repo AlonaBot/htmlrender --json event,headSha,status,conclusion,jobs,url
gh run view RUN_ID --repo AlonaBot/htmlrender --log-failed
```

区分 pending、skipped、failed 与 success。失败先定位第一个因果错误，区分代码、环境和基础设施；有改动或明确的基础设施原因才重跑。

PR 元数据工作流把标题与正文当数据读取。产品检查使用只读仓库权限和合成凭据，个人维护资料与临时测试留在本机。

完成条件：PR 内容与当前改动一致，交付实际 URL、head 检查结果及影响合并的事项。GitHub 上的变更仅在授权范围内执行。
