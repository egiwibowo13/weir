# Changelog

All notable changes to Weir are listed here. The format follows Keep a Changelog and
the project uses semantic versioning.

## [0.1.0] - unreleased

First release.

### Gateway
- OpenAI compatible data plane: `POST /v1/chat/completions` (streaming and not), `POST /v1/embeddings`, `GET /v1/models`.
- Providers: OpenAI compatible endpoints, Anthropic, and Ollama for local models.
- Routes with a primary and fallbacks, timeouts and retries. A fallback never lowers the data class guard.
- Application keys with live and test kinds, per key rate limits (requests and tokens) shared through Redis.
- Response headers `X-Weir-Decision` and `X-Weir-Request-Id` on every answer.

### Privacy and policy
- Detector packs: global, Indonesia (NIK, NPWP, phone, address and more) and secrets (API keys, private keys, JWT, connection strings).
- Optional NER service for names, with a per request time budget.
- Custom detectors added from the dashboard or the admin API.
- Data classes, privacy modes, and policies written as YAML and evaluated with OPA. Policy simulator, versioning, publish, rollback and diff.
- Actions: allow, mask with reversible tokens, keep local, block. Credentials are always blocked.
- Output scanning with fail closed behavior, and standalone privacy API plus `pkg/privacy`.

### Governance
- Hash chained audit trail with verification and retention. Events hold types and counts only, never prompt text, response text or detected values.
- Usage per day, key and model, cost estimation from configured prices, budgets and alerts.
- Provider posture checks and health alerts.
- Optional OTLP tracing through `OTEL_EXPORTER_OTLP_ENDPOINT`.

### Dashboard
- Setup wizard, sign in, overview, applications and keys, providers, models and routes, policies editor, detectors, activity and event detail, usage, settings and admins.

### Operations
- Single container image, Docker Compose stack with Postgres and Redis, config from `weir.yaml` synced to the database.
- Credentials and application secrets are encrypted with `WEIR_MASTER_KEY`.
- End to end smoke test (`scripts/e2e.py`) and load test (`scripts/loadtest.py`).

### Release checks
- `govulncheck` (binary mode on the built `weir`): no vulnerabilities found.
- `pnpm audit` on `web/`: no known vulnerabilities.
- Load test and detector scan numbers are in `docs/benchmarks.md`.
