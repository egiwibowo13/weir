---
name: task
description: Implement one Weir task (e.g. /task T05) in this session, sequentially, without parallel subagents. Includes self review and ticking the tracker.
argument-hint: "<task ID, e.g. T05>"
disable-model-invocation: true
---

Implement task **$ARGUMENTS** from `docs/implementation-plan.md` directly in this session.

1. `git status` must be clean. Create a branch: `git switch -c task/$ARGUMENTS`.
2. Read `CLAUDE.md`, the task in plan section 10, and every section it references. If the task is a dashboard task (T28 to T36), also follow the `weir-ui` skill and open the design files it names. Otherwise follow the `weir-module` skill.
3. Confirm dependencies are ticked in plan section 12. If not, stop and say which.
4. Implement with tests. Run `make check` until it passes.
5. Commit with `git commit -s`, message starting with the task ID.
6. Spawn the `code-reviewer` subagent on this branch. Fix every BLOCKING finding, re run `make check`, commit.
7. `git switch main && git merge --no-ff task/$ARGUMENTS`, run `make check` again, tick the task in plan section 12, commit `chore: tick $ARGUMENTS`.
8. Report what was built, tests added, and the next ready tasks.
