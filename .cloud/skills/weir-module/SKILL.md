---
name: weir-module
description: Rules and checklist for writing Go code inside a Weir domain module (internal/modules/*), platform package, or gateway. Use whenever creating or changing Weir backend code.
user-invocable: false
---

# Working in a Weir backend module

Source of truth: `docs/implementation-plan.md` sections 3, 4, 6 to 9.

## Module layout (plan 4.1)
```
internal/modules/<name>/
  api.go        the ONLY file other modules may import: Service interface, public types, public errors
  module.go     New(deps Deps) *Module ; Service() ; Routes(r chi.Router)
  service.go    business logic
  handler.go    admin API routes of this module only
  repo.go       wraps sqlc code
  queries/*.sql sqlc queries for tables this module owns
  dbgen/        generated, never edit
```

## Boundary rules (plan 4.2, enforced by depguard)
- Import other modules only via their root package (api.go). Never `.../dbgen` or other subpackages (exception: `catalog/providers` for gateway).
- Only read/write tables your module owns (table in plan 4.2). Need data from another domain? Call its Service.
- `internal/platform/*` never imports modules or gateway.
- Dependencies come in through `Deps`. No globals, no init side effects.

## Checklist before you finish
- [ ] Context first param; errors wrapped with `%w`; client errors via `platform/apierror`.
- [ ] Money as `decimal.Decimal` / `numeric`, never float.
- [ ] Time in UTC via `platform/clock` so tests can control it.
- [ ] Nothing sensitive in logs, audit, metrics, traces or error messages. Types and counts only.
- [ ] Secrets and credentials encrypted with `platform/crypto` before storage.
- [ ] RE2 regex only.
- [ ] New SQL in `queries/`, then `make sqlc`. Schema changes only via a new migration file AND an update to plan section 6 (contract change: stop and ask first).
- [ ] Unit tests table driven; integration tests with testcontainers (Postgres, Redis).
- [ ] `make check` passes.
