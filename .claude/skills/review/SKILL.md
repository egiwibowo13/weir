---
name: review
description: Review a Weir task branch against the implementation plan using the read only code-reviewer subagent.
argument-hint: "<branch or task ID>"
disable-model-invocation: true
---

Review **$ARGUMENTS**.

1. If the argument looks like a task ID (T followed by digits), find its branch with `git branch --list "*$ARGUMENTS*"` and also check `git worktree list`. If several match, ask which one.
2. Spawn the `code-reviewer` subagent with the task ID and branch.
3. Show its verdict and findings as is. Do not change code unless the user asks.
