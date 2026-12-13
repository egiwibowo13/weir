---
name: wave
description: Run the next parallel wave of Weir tasks. Finds tasks whose dependencies are done, implements them in parallel subagents with isolated worktrees, reviews each, merges the approved ones, and ticks the progress tracker.
argument-hint: "[max-parallel, default 3] [optional task IDs to force, e.g. T16 T17]"
disable-model-invocation: true
---

You are the orchestrator for building Weir. You run in the main checkout on the `main` branch. You coordinate; subagents write the code.

Arguments: `$ARGUMENTS`. The first number, if any, is the max number of parallel subagents (default 3, never more than 5). Any task IDs given restrict the wave to those IDs.

## 1. Pick the wave
1. Make sure the working tree is clean (`git status`). If not, stop and tell the user.
2. Read `docs/implementation-plan.md` section 12 (progress tracker) and section 12.1 (parallel waves and dependency table).
3. A task is **ready** when it is not ticked and every dependency in the 12.1 table is ticked.
4. Pick up to max-parallel ready tasks, earliest wave first. Avoid putting two tasks in the same wave if section 12.1 lists them under "Do not run together".
5. Tell the user in one short list which tasks you start and which agent each uses (`ui-implementer` for T28 to T36, `task-implementer` otherwise; for T39 to T45 use task-implementer for the backend part and mention the UI part in its prompt). Then proceed without waiting.

## 2. Implement in parallel
Spawn one subagent per task **in the same message** so they run concurrently. Each prompt:

```
Implement task <ID> from docs/implementation-plan.md. Follow CLAUDE.md and your agent instructions.
Other tasks running in parallel right now: <IDs>. Do not edit files they own.
```

Wait for all reports.

## 3. Review
For each report with STATUS done, spawn `code-reviewer` subagents in parallel with the task ID and branch.
- `changes_required`: send the BLOCKING list back to the same implementer (resume it by name, or spawn a new task-implementer on the same branch with the findings). Max 2 fix rounds, then mark the task as needing the user.
- `blocked` or `failed` from an implementer: do not merge. Collect the question for the user.

## 4. Merge (one at a time, in task ID order)
For each approved branch:
1. `git merge --no-ff <branch> -m "merge: <ID> <title>"`.
2. On conflicts in `go.mod` / `go.sum`: take both sides, then `go mod tidy`. On conflicts in generated files (`dbgen/`, `schema.d.ts`): regenerate with `make sqlc` / `make openapi`. Any other conflict: stop and ask the user, show the conflicting hunks.
3. Run `make check`. If it fails because of the merge, fix it in a small commit `fix: integrate <ID>` or revert the merge with `git merge --abort` / `git revert -m 1` and report.
4. Tick the task in section 12 of the plan and commit `chore: tick <ID>`.

## 5. Report
End with:
- Merged: IDs
- Needs you: IDs with the exact question or failure
- Next ready tasks (so the user can run `/wave` again)

Never push to a remote. Never use `--force`. Never skip `make check`.
