#!/usr/bin/env bash
# 拒绝将本机维护资料、运行数据、临时测试与凭据提交到公共仓库。
set -euo pipefail

paths=$(mktemp)
trap 'rm -f "$paths"' EXIT
git ls-files -z > "$paths"
rejected=0
while IFS= read -r -d '' path; do
  case "$path" in
    .env.example|.agents/skills/*/SKILL.md|.agents/skills/*/agents/openai.yaml)
      ;;
    .agents/*|spec/*|docs/specs/*|docs/adr/*|docs/goals/*|docs/execution-order.md|docs/benchmarks.md|maintenance/*|goal-[0-9]*/*)
      printf 'Repository contains personal maintenance files: %q\n' "$path"
      rejected=1
      ;;
    .claude/*|.codex/*|.serena/*|.playwright-cli/*|.pi/*|.gemini/*|docs/superpowers/*|docs/plans/*|delegation-skills-workspace/*|experiments/*|tmp/*|.repo/*|.worktrees/*|*_local_test.go|*.local.test.ts|*.local.test.tsx|.env|*.env|.env.*|*/.env.*)
      printf 'Repository contains local-only files: %q\n' "$path"
      rejected=1
      ;;
  esac
done < "$paths"
exit "$rejected"
