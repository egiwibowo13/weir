---
name: progress
description: Show Weir build progress, tasks ready to start now, open task branches and worktrees.
disable-model-invocation: true
allowed-tools: Read, Grep, Bash(git branch*), Bash(git worktree list*), Bash(git log*)
---

1. Read `docs/implementation-plan.md` sections 12 and 12.1.
2. Show a compact table per milestone: done / total.
3. List tasks that are **ready now** (not ticked, all dependencies ticked), with the agent type that would run each.
4. Run `git worktree list` and `git branch --list "task/*" "worktree-*"` and list unmerged task branches with their last commit (`git log -1 --oneline <branch>`).
5. Suggest the next command: `/wave` (with a sensible max parallel) or `/task <ID>`.

Do not change any file.
