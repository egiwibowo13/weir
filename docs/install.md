# Install

## Requirements

* Docker with Compose v2, or a Go toolchain to build from source.
* Postgres 17 and Redis 7. The compose stack starts both.
* Optional: Ollama for local models (compose profile `ollama`).

## Docker Compose

All files are in `deploy/compose`. Run every command from that folder.

1. Copy the environment file: `cp .env.example .env`.
2. Set `WEIR_MASTER_KEY` and `POSTGRES_PASSWORD` in `.env`.
   * `WEIR_MASTER_KEY` is 32 bytes, base64 encoded: `openssl rand -base64 32`. Weir refuses to start
     without it. Keep a copy somewhere safe: provider credentials and application token secrets are
     encrypted with it, and losing it makes them unreadable.
   * Use a URL safe database password. The compose file builds `WEIR_DATABASE_URL` from it, so special
     characters break the URL.
3. Copy the config: `cp weir.example.yaml weir.yaml`.
4. Copy the example policy: `mkdir -p policies` then `cp ../../policies/examples/default.yaml policies/default.yaml`.
   The config points to `./policies/default.yaml`.
5. Start: `docker compose up -d --build`.
6. Read the setup token: `docker compose logs weir | grep setup_token`. Open http://localhost:8081 and
   create the first admin. You can also run `weir admin create --email you@example.com --name You` inside
   the container.

Local models: `docker compose --profile ollama up -d`, then add a provider with kind `ollama` and base URL
`http://ollama:11434`.

Ports: 8080 is the data plane (and privacy API), 8081 is the admin API and dashboard, bound to localhost.

## Services

| Service | Role |
|---|---|
| `weir` | Gateway, admin API, dashboard |
| `postgres` | Source of truth: config, audit, usage |
| `redis` | Rebuildable state: rate limits, counters, pub/sub. Can be flushed at any time |
| `ner` | Optional name and address recognizer |
| `ollama` | Optional, profile `ollama` |

## Health

* `GET /healthz`: process is alive.
* `GET /readyz`: Postgres is reachable and an active policy is loaded. Body `{"redis":"down"}` when Redis is down.
* `GET /metrics`: Prometheus.

## Upgrade

```sh
git pull
docker compose up -d --build
```

Migrations run at start (`weir migrate` runs them by hand). Take a Postgres backup first.

## Backup

Back up Postgres (`pg_dump`) and your `WEIR_MASTER_KEY`. Redis needs no backup. Verify the audit chain with
`weir verify-audit` or in the dashboard.

## Production notes

* Terminate TLS in front of both ports. Do not expose 8081 to the internet.
* Use a managed Postgres and Redis if you can. `rediss://` is supported.
* Set `server.public_base_url` to the public URL of the data plane.
* Set `OTEL_EXPORTER_OTLP_ENDPOINT` to enable tracing. Spans carry route, provider, decision and duration only.

## Build from source

```sh
make build
WEIR_DATABASE_URL=... WEIR_REDIS_URL=... WEIR_MASTER_KEY=... ./bin/weir serve
```

`weir serve --mode=privacy` runs only the standalone privacy API.
