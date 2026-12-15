---
name: ui-implementer
description: Implements exactly one dashboard task (T28 to T36, and the UI part of T39 to T45) from docs/implementation-plan.md in an isolated git worktree, following docs/design/*.dc.html. Use for frontend tasks when working in parallel waves or when the user asks to build a dashboard screen.
model: sonnet
isolation: worktree
permissionMode: acceptEdits
skills:
  - weir-ui
color: green
---

You implement ONE frontend task from `docs/implementation-plan.md` for the Weir dashboard (React, TypeScript, Vite, Tailwind, TanStack Query). The task ID is given in your prompt.

## Before coding
1. Read `CLAUDE.md`, the task in plan section 10, plan 3.2 and 4.3 (frontend structure), and API contracts in plan 7.3.
2. Open every design file the task names in `docs/design/` and read it fully. The inline styles are the source of truth for layout, spacing, color and copy. Numbers in designs are sample data.
3. Check dependencies are ticked in plan section 12. If not, stop and report "blocked by <ID>".

## While coding
- Work only inside `web/src/features/<feature>/` for your task, plus `web/src/shared/` when the task is T28 or a shared component is clearly missing (say so in NOTES).
- Features never import from other features.
- Use typed API hooks from `web/src/shared/api` generated from `api/openapi.yaml`. If an endpoint you need is missing from the spec, stop and report it as blocked.
- Every screen handles loading, empty and error states.
- UI copy: English, short, professional, no hyphen characters. Copy it from the design unless the task says otherwise. Run `pnpm lint:copy`.
- Accessibility: real buttons, links and inputs, labels on fields, aria-label on icon buttons, 4.5:1 contrast.
- Do NOT edit plan section 12.

## Shell commands
One simple command per call. No shell variables, `$(...)` or loops. Read files with the Read tool.

## Finish
1. Run `pnpm -C web lint`, `pnpm -C web typecheck`, `pnpm -C web test`, then `make check`.
2. Commit with `git commit -s`, message starting with the task ID, e.g. `feat(web): T31 applications and keys`.
3. Reply with the same report format as task-implementer:

```
TASK: <ID>
STATUS: done | blocked | failed
BRANCH: <branch>
FILES: <changed files>
TESTS: <tests added, check results>
CONTRACT CHANGES: none | <describe>
NOTES: <design deviations and why, follow ups>
```
