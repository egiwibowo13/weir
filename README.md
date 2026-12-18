# Weir

Weir is an open source AI gateway for privacy and data governance. It sits between your applications and
model providers, speaks the OpenAI API, and decides for every request what may leave your network:
allow it, tokenize or mask sensitive values, keep it on a local model, or block it.

Pronounced "weer" (rhymes with "beer").

## What it does

* **OpenAI compatible gateway.** Point any OpenAI SDK at Weir. Chat completions (with streaming),
  embeddings and a model list. Providers: OpenAI, Anthropic, Ollama and OpenAI compatible servers.
* **Detectors.** Email, phone, cards, IBAN, IP, secrets and keys, Indonesian IDs (NIK, NPWP, KK, BPJS, bank
  account, plate), health terms and optional NER for names, organizations and addresses. RE2 only.
* **Policies.** A small YAML DSL, versioned, with draft, validate, publish and rollback.
* **Tokenization with restore.** `rina@example.com` becomes `<<EMAIL_2c91a0f3>>` on the way out and is
  restored in the answer.
* **Audit.** A hash chained event log that records types and counts, never content.
* **Governance.** Per application keys, rate limits, usage, cost, budgets and alerts.
* **Dashboard.** React admin UI on a separate port.
* **Standalone privacy API.** Scan, transform and restore without a model call.

## Quickstart

You need Docker with Compose v2.

```sh
git clone https://github.com/weirhq/weir.git
cd weir/deploy/compose
cp .env.example .env
cp weir.example.yaml weir.yaml
mkdir -p policies
cp ../../policies/examples/default.yaml policies/default.yaml
```

Edit `.env` and set two values:

* `WEIR_MASTER_KEY`: 32 random bytes, base64 encoded. Generate one with `openssl rand -base64 32`.
* `POSTGRES_PASSWORD`: a URL safe password (letters and digits). It is placed inside a database URL, so
  characters such as `@`, `/`, `:` or `?` break the connection.

Then start the stack:

```sh
docker compose up -d --build
docker compose logs weir | grep setup_token
```

1. Open http://localhost:8081 and enter the setup token from the log to create the first admin.
2. Add a provider and a model, then a route, in the dashboard (or in `weir.yaml`).
3. Create an application and an API key. The key is shown once.
4. Call the gateway:

```sh
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer wr_live_..." \
  -H "Content-Type: application/json" \
  -d '{"model":"chat_default","messages":[{"role":"user","content":"Mail rina@example.com"}]}'
```

Notes:

* The admin port (8081) is bound to localhost in the compose file. Put it behind your own TLS proxy before
  exposing it.
* Email alerts are stored only, not sent. Alerts show in the dashboard. SMTP delivery is not implemented.

## Documentation

| Document | Content |
|---|---|
| [docs/install.md](docs/install.md) | Install, upgrade, backup, production notes |
| [docs/config.md](docs/config.md) | Environment variables and `weir.yaml` |
| [docs/api.md](docs/api.md) | Data plane, privacy API and admin API |
| [docs/policies.md](docs/policies.md) | Policy DSL, modes and examples |
| [docs/detectors.md](docs/detectors.md) | Detector list and custom detectors |
| [docs/security.md](docs/security.md) | Threat model, what is stored, OWASP and UU PDP mapping |
| [docs/benchmarks.md](docs/benchmarks.md) | Detector benchmark results |

## Development

```sh
make dev      # run locally
make check    # lint and tests
make build
make bench
```

See [CONTRIBUTING.md](CONTRIBUTING.md). Report vulnerabilities as described in [SECURITY.md](SECURITY.md).

## License

See [LICENSE](LICENSE).
