# API

The OpenAPI file for the admin and privacy APIs is `api/openapi.yaml`. It is the source of truth.

## Data plane (port 8080)

OpenAI compatible. Use any OpenAI SDK with `base_url` set to `http://host:8080/v1` and a Weir key.

| Method | Path | Notes |
|---|---|---|
| POST | `/v1/chat/completions` | `model` is a route name or a model slug. `stream: true` is supported |
| POST | `/v1/embeddings` | OpenAI format |
| GET | `/v1/models` | Routes the application may use |
| GET | `/healthz` | 200 while the process is alive |
| GET | `/readyz` | 200 when the database is reachable and a policy is loaded |
| GET | `/metrics` | Prometheus |

Request headers:

* `Authorization: Bearer wr_live_...` (required)
* `X-Weir-End-User` (optional). Hashed with an instance salt before storage.
* `X-Weir-Data-Class` (optional). Raises the minimum data class.

Response headers: `X-Weir-Request-Id`, `X-Weir-Decision` (`allowed`, `masked`, `kept_local`, `logged_only`),
`X-Weir-Data-Class`.

### Errors

```json
{ "error": { "message": "Request contains credentials", "type": "weir_policy", "code": "blocked_by_policy", "param": null } }
```

| Condition | HTTP | `code` |
|---|---|---|
| Bad, revoked or expired key | 401 | `invalid_api_key` |
| Blocked by policy | 403 | `blocked_by_policy` |
| Unknown route / model not allowed for the data class | 404 / 403 | `route_not_found` / `model_not_allowed_for_data` |
| Rate limit (with `Retry-After`) | 429 | `rate_limited` |
| Budget used up with `on_exhaust=block` | 429 | `budget_exceeded` |
| Strict mode and a detector failed | 503 | `privacy_check_unavailable` |
| Strict mode and audit cannot accept events | 503 | `audit_unavailable` |
| All providers failed | 502 | `upstream_unavailable` |

## Privacy API (port 8080)

Enabled with `weir serve --mode=privacy` or `privacy.standalone_api: true`. Uses the same application keys.
It is stateless: the token mapping is returned to the caller and not stored.

```
POST /privacy/v1/scan
  { "text": "..." } or { "messages": [ {role, content} ] }
  -> { "data_class": "confidential", "detections": [ { "type": "EMAIL", "start": 24, "end": 41, "score": 1.0, "message_index": 0 } ] }

POST /privacy/v1/transform
  { "text" | "messages", "action": "tokenize" | "mask" }
  -> { "text" | "messages", "data_class", "detections": [ {type, count} ], "mapping": { "<<EMAIL_2c91a0f3>>": "..." } }

POST /privacy/v1/restore
  { "text": "...", "mapping": { ... } }
  -> { "text": "...", "unresolved_tokens": [] }
```

`mapping` appears only for `tokenize`. Treat it as sensitive: it contains the original values.

## Admin API (port 8081, prefix `/admin/v1`)

Authentication is the `weir_session` cookie (HttpOnly, SameSite=Lax) plus an `X-CSRF-Token` header on every
method except GET. Requests without a session must send `Content-Type: application/json`. Lists use cursor
pagination: `?limit=50&cursor=...` returns `{ "data": [...], "next_cursor": "..." }`.

| Area | Endpoints |
|---|---|
| Setup | `GET /setup/status`, `POST /setup` |
| Auth | `POST /auth/login`, `POST /auth/logout`, `GET /auth/me` |
| Admins | `GET /admins`, `POST /admins/invites`, `DELETE /admins/invites/{id}`, `POST /admins/invites/{token}/accept`, `DELETE /admins/{id}` |
| Overview | `GET /overview?range=24h|7d|30d` |
| Applications | `GET/POST /applications`, `GET/PATCH/DELETE /applications/{id}` |
| API keys | `GET/POST /applications/{id}/keys` (the key is returned once), `POST /keys/{id}/revoke` |
| Providers | `GET/POST /providers`, `PATCH/DELETE /providers/{id}`, `POST /providers/{id}/test` |
| Models | `GET/POST /models`, `PATCH/DELETE /models/{id}` |
| Routes | `GET/POST /routes`, `PATCH/DELETE /routes/{id}` |
| Policies | `GET /policy-sets/default`, `.../versions`, `.../versions/{v}`, `PUT .../draft`, `POST .../draft/validate`, `POST .../draft/impact`, `POST .../publish`, `POST .../rollback` |
| Simulator | `POST /simulate` |
| Detectors | `GET /detectors`, `PATCH /detectors/{id}`, `POST /detectors/custom`, `POST /detectors/custom/test`, `DELETE /detectors/custom/{id}` |
| Activity | `GET /events`, `GET /events/{id}`, `POST /events/verify`, `GET /events/export.csv` |
| Usage | `GET /usage` |
| Budgets | `GET /budgets`, `PUT/DELETE /budgets/{scope}/{scope_id}` |
| Settings | `GET /settings`, `PATCH /settings` |
| Alerts | `GET /alerts?open=true`, `POST /alerts/{id}/resolve` |

`PATCH /settings` applies at once, without a restart. A field that weir.yaml sets is refused with `409 managed_by_file`;
`GET /settings` lists those fields in `managed_by_file`. The audit event records the changed keys only.

Errors: `{ "error": { "code": "validation_failed", "message": "...", "fields": { "name": "Required" } } }`.

## Metrics

`weir_requests_total{decision,data_class,route}`, `weir_overhead_seconds`,
`weir_provider_latency_seconds{provider}`, `weir_detector_errors_total`, `weir_redis_errors_total`.
Labels never contain content.
