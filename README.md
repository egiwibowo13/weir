<h1 align="center">Weir</h1>

<p align="center">
  <strong>Decide what leaves your network before it reaches an AI model.</strong><br>
  A self hosted AI gateway for privacy and data governance. Drop in, OpenAI compatible.
</p>

<p align="center">
  <img src="docs/assets/concept.svg" alt="Weir sits between your apps and model providers. It detects sensitive values, applies a policy (allow, mask, keep local or block) and writes an audit log of types and counts." width="900">
</p>

Every prompt your team sends to a cloud model can carry emails, ID numbers, health details or API keys.
Weir sits in the middle, reads each request, and applies your policy before anything leaves. Your apps
change one line: the base URL.

```python
from openai import OpenAI

client = OpenAI(base_url="http://localhost:8080/v1", api_key="wr_live_...")
client.chat.completions.create(
    model="chat_default",
    messages=[{"role": "user", "content": "Mail rina@example.com the summary"}],
)
# The provider sees <<EMAIL_2c91a0f3>>. Your app gets the real address back in the answer.
```

Pronounced "weer" (rhymes with "beer").

## Why Weir

| Without a gateway | With Weir |
|---|---|
| Each app handles privacy on its own, or not at all | One policy for every app and every provider |
| Secrets and personal data go to the cloud in plain text | Masked, kept on a local model, or blocked |
| No record of what was sent | Hash chained audit log of types and counts, never content |
| Costs and keys are scattered | Per application keys, rate limits, budgets and alerts |
| Indonesian IDs are missed by generic tools | Built in NIK, NPWP, KK, BPJS and more |

## Four outcomes per request

* **Allow.** Nothing sensitive found. The request goes to the model you chose.
* **Mask.** Sensitive values become tokens like `<<EMAIL_2c91a0f3>>` on the way out and are restored in the answer.
* **Keep local.** The request is routed to your own model (for example Ollama) and never reaches the cloud.
* **Block.** Secrets and keys stop at the gateway with a clear error.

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
git clone https://github.com/egiwibowo13/weir.git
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

Weir is open source under the [Apache License 2.0](LICENSE). You may use, modify and distribute it,
including for commercial purposes, as long as you keep the license and copyright notices.
