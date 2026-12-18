# Configuration

Weir reads environment variables and an optional `weir.yaml`. Secrets come from the environment, never
from the file.

## Environment variables

| Variable | Required | Description |
|---|---|---|
| `WEIR_CONFIG` | No | Path to `weir.yaml`. Default `./weir.yaml` |
| `WEIR_DATABASE_URL` | Yes | Postgres DSN |
| `WEIR_REDIS_URL` | Yes | For example `redis://redis:6379/0`. `rediss://` enables TLS |
| `WEIR_MASTER_KEY` | Yes | 32 bytes, base64. AES GCM key for credentials and secrets. Weir will not start without it |
| `WEIR_LOG_LEVEL` | No | `debug`, `info` (default), `warn`, `error` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | No | Standard OpenTelemetry variable. OTLP HTTP tracing is on only when set |

Any other variable can be referenced from the file, for example `${OPENAI_API_KEY}`. The compose file
passes `OPENAI_API_KEY` and `ANTHROPIC_API_KEY` through from `.env`.

In compose, set `POSTGRES_PASSWORD` in `.env` with a URL safe value. The file builds
`WEIR_DATABASE_URL` from it.

## weir.yaml

Every section is optional. Entities defined in the file are marked `managed_by_file` and are read only in
the dashboard.

Settings you save in the dashboard (name, timezone, default mode, detector packs, NER switch and retention)
apply at once on every instance, with no restart. A setting that the file sets is read only in the
dashboard and is changed in the file. The `secrets` pack always runs, whatever `detector_packs` lists.

```yaml
server:
  data_plane_addr: ":8080"
  admin_addr: ":8081"
  public_base_url: "https://weir.example.com"

organization:
  name: "Acme"
  timezone: "Asia/Jakarta"

privacy:
  default_mode: balanced            # monitor | balanced | strict
  detector_packs: [global, indonesia, secrets]
  ner:
    enabled: true
    url: "http://ner:8000"
    timeout_ms: 300

providers:
  anthropic:
    kind: anthropic
    api_key: ${ANTHROPIC_API_KEY}
    posture: { location: "Cloud, US", zero_retention: enabled, training_use: "no", source_url: "https://..." }
  local:
    kind: ollama
    base_url: "http://ollama:11434"
    posture: { location: "Local", zero_retention: local_only, training_use: "no" }

models:
  claude_sonnet: { provider: anthropic, model: "claude-sonnet-4-5", display_name: "Claude Sonnet", max_class: confidential, price_in_per_mtok: "3.00", price_out_per_mtok: "15.00" }
  llama_local:   { provider: local, model: "llama3.3:70b", display_name: "Llama 3.3 70B", max_class: restricted }

routes:
  chat_default: { primary: claude_sonnet, fallback: llama_local, timeout_ms: 30000, max_retries: 2 }
  chat_private: { primary: llama_local }

policies:
  files: ["./policies/default.yaml"]

audit:
  retention_days: 365
```

The names, prices and postures above are examples. Weir ships no prices and no provider data policies:
you set them in the file or the dashboard, and you verify them against the provider.

### Fields

* `provider.kind`: `openai`, `anthropic`, `ollama`, `openai_compatible`.
* `posture.zero_retention`: `not_set`, `enabled`, `not_available`, `local_only`. Strict mode only sends
  confidential data to providers with `enabled` or `local_only`.
* `model.max_class`: highest data class the model may receive: `public`, `internal`, `confidential`, `restricted`.
* Prices are per million tokens. A model without a price shows "No price set" and cost is not counted.
* `privacy.default_mode`: see [policies.md](policies.md) for the behavior of each mode.

## Alerts and email

Alerts are stored and shown in the dashboard. The budget option for email alerts is stored only: Weir does
not send email.
