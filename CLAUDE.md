# Weir: instructions for coding agents

Weir is an open source AI gateway for privacy and data governance (Go backend, React dashboard).
Source of truth: docs/implementation-plan.md (tasks, contracts) and docs/blueprint.md (product).

## Workflow
- Sequential: `/task <ID>`. Parallel: `/wave [max]` runs ready tasks in subagents with isolated worktrees,
  reviews them with the code-reviewer agent, merges, and ticks the tracker. `/progress` shows status.
- Agents: task-implementer (backend), ui-implementer (dashboard), code-reviewer (read only).
- Subagents never edit plan section 12 and never edit shared wiring (internal/server/wire.go,
  web/src/app/router.tsx, sqlc.yaml, Makefile) unless their task says so.
- Work on exactly one task ID from docs/implementation-plan.md section 10, in order, respecting dependencies.
- Read the task, the referenced sections, and any referenced docs/design/*.dc.html before coding.
- If the plan does not answer a decision that changes a contract (DB schema, API shape, config format,
  privacy behavior), stop and ask. Small internal choices: decide and explain in the PR description.
- Finish with `make check` passing. In sequential mode (`/task`) tick the task in section 12; in parallel
  mode only the `/wave` orchestrator ticks it after merging.

## Autonomy
Do without asking:
- When the user asks to continue, run the next wave by following `.claude/skills/wave/SKILL.md`, subagents included
  (at most 3 implementers in parallel).
- Run tests and `make check`, commit, send review findings back to the implementer (max 2 fix rounds),
  merge branches that pass review and `make check` into local `main`, and tick the tracker.
- Settle small internal choices and report them at the end instead of stopping.

Still ask first: `git push`, anything that changes a contract (DB schema, API shape, config format, privacy
behavior), deleting data or work that is not your own, and any change to permission settings.

Shell commands (main session and subagents): one simple command per call, no shell variables, `$(...)` or loops.
Read files with the Read tool. This avoids permission prompts from the read block.

## Hard rules
- Never write prompt text, response text, detected values, API keys, or credentials to logs, audit
  events, metrics, traces, error messages, or test snapshots. Record only types and counts.
- Provider credentials and application token secrets are always encrypted with WEIR_MASTER_KEY.
- Use RE2 (`regexp`) only. No regex engines with backtracking.
- Code is modular per domain (plan section 4). A module may import another module only through its
  root package (api.go). Never import another module's dbgen, internal, or other subpackages.
  Never read or write another module's tables; call its Service. Only `reporting` may run read only
  cross module queries. depguard enforces this in CI.
- Frontend: features never import from other features, only from shared/.
- No ORM. SQL lives in internal/modules/<module>/queries and is generated with sqlc.
- Postgres is the source of truth. Redis only holds rebuildable state (rate limits, counters, pub/sub).
- UI copy is English, short, professional, and contains no hyphen characters. Run `pnpm lint:copy`.
- Do not hardcode model prices or provider data policies. They come from config or the admin UI.

## Commands
make dev | make check | make test | make build | make sqlc | make openapi | make bench

## Skills
/task <ID> · /wave [max] [IDs] · /review <ID|branch> · /progress
