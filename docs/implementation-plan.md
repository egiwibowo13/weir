# Weir: Implementation Plan (MVP)

> Status: **FINAL v1.1** (13 Desember 2026, tambah mode kerja paralel: bagian 12.1). Semua keputusan di bagian 1 sudah dikunci. Dokumen ini adalah acuan tunggal untuk agent (Claude Sonnet) yang mengimplementasikan Weir.
> Dokumen pendamping: `docs/blueprint.md` (Technical Blueprint v1.3) dan `docs/design/*.dc.html` (desain UI).

---

## 0. Cara memakai dokumen ini (untuk agent)

1. Baca urut: dokumen ini → `docs/blueprint.md` bagian 3, 4, 6, 7 → file desain yang disebut di task.
2. Kerjakan task **berurutan** sesuai ID (T01, T02, ...). Jangan mulai task yang dependensinya belum selesai.
3. Satu task = satu branch + satu PR. Judul PR: `T07: Postgres repositories`.
4. Setiap task punya **Kriteria selesai**. Task baru boleh ditandai selesai kalau semua kriteria terpenuhi dan `make check` lulus.
5. Jika dokumen ini tidak menjawab sebuah keputusan teknis yang **mengubah kontrak** (schema DB, bentuk API, format config, perilaku privasi), **berhenti dan tanya**. Untuk detail kecil di dalam sebuah fungsi, putuskan sendiri dan tulis alasannya di deskripsi PR.
6. Setelah task selesai, centang di bagian 12 (Progress tracker). **Pengecualian mode paralel:** subagent tidak pernah mengedit bagian 12; orchestrator (`/wave`) yang mencentang setelah merge.
7. Mode kerja ada dua: **sekuensial** dengan `/task <ID>`, atau **paralel** dengan `/wave` yang menjalankan beberapa task sekaligus di git worktree terpisah. Lihat bagian 12.1 dan `docs/agent-workflow.md`.

Aturan yang tidak boleh dilanggar (juga ada di `CLAUDE.md`, bagian 13):
- **Isi prompt, isi response, dan nilai data sensitif tidak pernah ditulis ke log, audit, metrics, trace, atau error message.** Hanya tipe dan jumlah.
- Credential provider dan secret aplikasi selalu dienkripsi di database.
- Copy UI dalam bahasa Inggris, singkat, tanpa karakter tanda hubung "-".

---

## 1. Keputusan teknis (semua sudah dikunci, 13 Desember 2026)

| # | Topik | Keputusan |
|---|---|---|
| Q18 | Go module path dan nama GitHub org | `github.com/egiwibowo13/weir` (placeholder, mudah diganti dengan find & replace) |
| Q19 | Styling dashboard | Tailwind CSS dengan token warna dan font dari desain |
| Q20 | Protokol ke container NER | **HTTP JSON** (bukan gRPC). Lebih sederhana untuk MVP, latensi masih wajar di jaringan internal |
| Q21 | Cara policy YAML dijalankan di OPA | Policy disimpan sebagai **data JSON**, dievaluasi oleh satu modul Rego generik yang ditulis tangan (bukan generate Rego per policy). Rego mentah dari user tetap bisa ditambahkan sebagai modul advanced |
| Q22 | Admin pertama dibuat bagaimana | Saat database kosong, Weir mencetak **setup token** sekali di log. Halaman Setup meminta token itu. Juga tersedia CLI `weir admin create` |
| Q23 | Port | Dua port: **8080** untuk data plane (dipakai aplikasi), **8081** untuk dashboard dan admin API (sebaiknya tidak dibuka ke publik) |
| Q24 | Tracing OpenTelemetry | Prometheus metrics di P0, OpenTelemetry tracing di P1 |
| Q25 | Kontribusi open source | DCO (`Signed-off-by`), bukan CLA |
| Q26 | Rate limit multi node | **Redis sejak MVP** (wajib). Dipakai untuk rate limit, invalidasi cache API key, dan counter budget, supaya akurat walau Weir berjalan di banyak instance |
| Q27 | Font dashboard | IBM Plex Sans dan Mono di-bundle lewat `@fontsource` (tidak memanggil Google Fonts, karena produk ini soal privasi) |

---

## 2. Tech stack (terkunci)

Gunakan versi stable terbaru saat task dikerjakan, lalu kunci di `go.mod` / `package.json`.

| Area | Pilihan | Catatan |
|---|---|---|
| Bahasa backend | Go (stable terbaru) | |
| HTTP router | `github.com/go-chi/chi/v5` | |
| Database | PostgreSQL 16+ | |
| Cache dan counter | Redis 7+ (wajib, Q26) | Client `github.com/redis/go-redis/v9`, rate limit `github.com/go-redis/redis_rate/v10` (algoritma GCRA) |
| Driver DB | `github.com/jackc/pgx/v5` | |
| Query | `sqlc` (SQL tertulis, kode Go digenerate) | Tidak memakai ORM. Satu entri `sql` di `sqlc.yaml` per modul |
| Migration | `github.com/pressly/goose/v3`, file SQL di `internal/platform/db/migrations` | Satu skema untuk semua modul, di-embed ke binary |
| Policy | `github.com/open-policy-agent/opa/v1/rego` (embedded) | |
| Config | `gopkg.in/yaml.v3` + env var | |
| Logging | `log/slog` (JSON) | |
| Metrics | `github.com/prometheus/client_golang` | |
| Tracing (P1) | `go.opentelemetry.io/otel` | |
| Desimal uang | `github.com/shopspring/decimal` | Untuk biaya, jangan float |
| Password | `golang.org/x/crypto/argon2` (argon2id) | |
| Enkripsi | AES 256 GCM dari stdlib `crypto/aes` + `crypto/cipher` | |
| ID | ULID (`github.com/oklog/ulid/v2`) untuk event, UUID v7 untuk entitas | |
| Test DB | `github.com/testcontainers/testcontainers-go` (Postgres dan Redis) | |
| Lint | `golangci-lint` dengan `depguard` untuk batas modul | |
| NER service | Python, FastAPI, `presidio-analyzer`, spaCy model multibahasa | Container terpisah `ner` |
| Frontend | Vite + React + TypeScript | |
| Routing FE | React Router | |
| Data fetching | TanStack Query | |
| Styling | Tailwind CSS (Q19) | |
| Font | `@fontsource/ibm-plex-sans`, `@fontsource/ibm-plex-mono` | |
| Tipe API di FE | `openapi-typescript` dari `api/openapi.yaml` | |
| Test FE | Vitest + Testing Library, Playwright untuk smoke test | |
| Paket FE | pnpm | |
| Deploy | Docker multi stage, Docker Compose | |

---

## 3. Konvensi

### 3.1 Backend
- Kode dipecah per domain sesuai bagian 4. Aturan antar modul di 4.2 wajib diikuti. Library publik hanya `pkg/privacy`.
- Modul lain hanya boleh memakai yang ada di `api.go`. Dependensi disuntikkan lewat `New(Deps)`, tidak ada variabel global.
- Error: bungkus dengan `fmt.Errorf("...: %w", err)`. Error yang dikirim ke client memakai tipe `apierror.Error` (bagian 7.4).
- `context.Context` selalu parameter pertama.
- Logging: `slog` dengan field terstruktur. Dilarang memasukkan isi prompt/response, nilai deteksi, API key, atau credential. Tambahkan test yang memastikan log tidak mengandung string sampel sensitif (T41).
- Waktu selalu UTC di database, `timestamptz`.
- Uang: `numeric(12,6)` di DB, `decimal` string di JSON (contoh `"2140.500000"`), jangan float.

### 3.2 Frontend
- Struktur per fitur sesuai 4.3. Komponen yang dipakai lebih dari satu fitur dipindah ke `shared/`.
- Semua copy UI: bahasa Inggris, singkat, **tanpa tanda hubung "-"**. Ada lint script `pnpm lint:copy` (T36) yang memeriksa string JSX.
- Ikuti desain di `docs/design/<Nama>.dc.html` untuk layout, warna, dan teks. Angka di desain adalah data contoh, ganti dengan data API.
- Aksesibilitas: elemen interaktif memakai `<button>`, `<a>`, `<input>` asli, kontras minimal 4.5:1.

### 3.3 Git
- Conventional commits: `feat:`, `fix:`, `test:`, `docs:`, `chore:`.
- Setiap commit memakai `Signed-off-by` (DCO).

### 3.4 Perintah standar (dibuat di T01)
```
make dev        # jalankan postgres + redis + ner via compose, lalu weir serve dan vite dev
make check      # lint + test backend + frontend
make test       # go test ./... (termasuk integration dengan testcontainers)
make build      # build frontend, embed, build binary
make docker     # build image
make sqlc       # generate query code
make openapi    # generate tipe TS dari api/openapi.yaml
```

---

## 4. Struktur repository (final, modular per domain)

Kode backend dipecah per **domain (modul)**. Setiap modul memiliki handler admin, service, repository, query SQL, dan tipe datanya sendiri. Kode bersama yang tidak punya logika bisnis ada di `internal/platform`.

```
/cmd/weir/                      main.go, subcommand: serve, migrate, admin, verify-audit, version
/internal/platform/             kode bersama tanpa logika bisnis
    config/                     load weir.yaml + env, validasi
    db/                         pgx pool, transaksi, migrations/*.sql (satu skema)
    cache/                      client Redis, prefix key, pub/sub weir:events
    crypto/                     AES GCM, argon2id, HMAC, random token
    httpx/                      helper JSON, paginasi cursor, middleware umum, CSRF
    apierror/                   format error OpenAI dan admin
    telemetry/                  slog, Prometheus, OpenTelemetry
    clock/                      waktu yang bisa di mock untuk test
/internal/modules/              satu folder per domain
    identity/                   admin, session, undangan, setup token, CLI admin
    apps/                       aplikasi, API key, secret tokenisasi, verifikasi key
    catalog/                    provider, model, route, health check, data posture
        providers/              adapter: openai.go, anthropic.go (ollama memakai openai compatible)
    privacy/                    engine, klasifikasi, tokenizer, masker, restorer
        detectors/              global.go, indonesia.go, secrets.go, dictionary.go, custom.go, ner_client.go
    policy/                     DSL, validator, evaluator OPA, versi, simulator
        rego/weir.rego
    audit/                      writer, hash chain, verify, query activity, retensi
    usage/                      rate limit, usage, biaya, budget, alert
    settings/                   pengaturan organisasi, sinkronisasi weir.yaml ke DB
    reporting/                  query baca saja untuk Overview (lintas domain)
/internal/gateway/              orkestrator /v1/* dan pipeline, hanya memakai api.go modul
/internal/server/               wiring semua modul, router, dua listener, graceful shutdown
/internal/web/                  embed build frontend
/pkg/privacy/                   library publik (wrapper tipis ke internal/modules/privacy)
/api/openapi.yaml               kontrak admin API + privacy API
/web/                           Vite React app, dipecah per fitur (4.3)
/ner/                           Python service (Dockerfile, app.py, requirements.txt, tests)
/detectors/packs/               global.yaml, indonesia.yaml, secrets.yaml, health_terms_en.txt, health_terms_id.txt
/policies/examples/             default.yaml dan contoh lain
/deploy/compose/                docker-compose.yml, weir.example.yaml
/bench/                         generator data sintetis, runner benchmark detector
/docs/                          blueprint.md, implementation-plan.md, design/, install.md, config.md, api.md, policies.md, detectors.md, security.md
/scripts/                       e2e smoke test (Python OpenAI SDK)
CLAUDE.md, README.md, LICENSE (Apache 2.0), CONTRIBUTING.md (DCO), SECURITY.md, Makefile, sqlc.yaml, .golangci.yml
```

### 4.1 Isi standar satu modul

```
internal/modules/<nama>/
    api.go              SATU-SATUNYA file yang boleh diimpor modul lain: interface Service, tipe publik, error publik
    module.go           func New(deps Deps) *Module; Deps berisi platform + interface modul lain yang dibutuhkan
    service.go          implementasi Service (logika bisnis)
    handler.go          route admin API milik modul: func (m *Module) Routes(r chi.Router)
    repo.go             akses data, membungkus kode sqlc
    queries/*.sql       query sqlc khusus modul ini
    dbgen/              hasil generate sqlc (jangan diedit)
    *_test.go           unit test + integration test
    internal/           helper privat modul (opsional)
```

Wiring di `internal/server`:
```go
ident := identity.New(identity.Deps{DB: db, Crypto: c, Clock: clk})
apps  := apps.New(apps.Deps{DB: db, Cache: rc, Crypto: c, Audit: auditMod.Service()})
// ...
r.Route("/admin/v1", func(r chi.Router) {
    r.Use(ident.Service().RequireAdmin)
    apps.Routes(r); catalog.Routes(r); policy.Routes(r) // dst
})
```

### 4.2 Aturan antar modul (dicek otomatis)

1. Modul A hanya boleh mengimpor `internal/modules/B` (paket root, yang berisi `api.go`). Dilarang mengimpor `internal/modules/B/dbgen`, `B/internal`, atau sub paket lain milik B, kecuali `catalog/providers` yang memang diekspor untuk gateway.
2. `internal/platform/*` tidak boleh mengimpor `internal/modules/*` atau `internal/gateway`.
3. Modul tidak boleh mengimpor `internal/gateway` atau `internal/server`.
4. Tidak ada dependensi melingkar antar modul. Arah yang diizinkan:
   `identity` ← `apps` ← `usage`; `catalog` ← `policy`; `privacy` ← `policy`; semua modul boleh memakai `audit` (lewat interface `audit.Writer`); `reporting` boleh membaca semuanya; `gateway` memakai semuanya.
5. **Kepemilikan tabel** (hanya modul pemilik yang menulis dan membaca, kecuali `reporting` yang boleh membaca):

| Modul | Tabel |
|---|---|
| identity | `admins`, `admin_sessions`, `admin_invites` |
| settings | `organization`, `projects` |
| apps | `applications`, `api_keys` |
| catalog | `providers`, `models`, `routes` |
| privacy | `detector_overrides`, `custom_detectors` |
| policy | `policy_sets`, `policy_versions` |
| audit | `audit_events` |
| usage | `usage_daily`, `budgets`, `alerts` |

6. Foreign key lintas modul tetap boleh di skema (demi integritas), tapi query JOIN lintas modul hanya boleh di `reporting`.
7. Aturan 1 sampai 3 ditegakkan dengan `depguard` di `.golangci.yml`. CI gagal jika dilanggar.

### 4.3 Frontend per fitur

```
/web/src/
    app/                router, layout, provider TanStack Query
    shared/             api client, komponen dasar (Sidebar, Card, Table, Dialog, dst), token desain, util
    features/
        auth/  setup/  overview/  applications/  catalog/  policies/
        detectors/  activity/  usage/  settings/
```
Setiap folder fitur berisi `pages/`, `components/`, `api.ts` (hook TanStack Query), dan test. Fitur tidak boleh mengimpor file dari fitur lain, hanya dari `shared/`. Ditegakkan dengan ESLint `import/no-restricted-paths`.

---

## 5. Konfigurasi

### 5.1 Environment variable
| Variabel | Wajib | Keterangan |
|---|---|---|
| `WEIR_CONFIG` | Tidak | Path `weir.yaml`. Default `./weir.yaml` |
| `WEIR_DATABASE_URL` | Ya | DSN Postgres |
| `WEIR_REDIS_URL` | Ya | Contoh `redis://redis:6379/0`. Mendukung `rediss://` untuk TLS |
| `WEIR_MASTER_KEY` | Ya | 32 byte base64. Kunci AES GCM untuk credential dan secret. Tanpa ini Weir menolak start |
| `WEIR_LOG_LEVEL` | Tidak | `debug`, `info` (default), `warn`, `error` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Tidak | Variabel standar OpenTelemetry. Tracing OTLP HTTP aktif hanya jika diisi. Span hanya berisi route, provider, decision, dan durasi, tanpa konten |
| Variabel yang dirujuk config | Sesuai config | Contoh `${OPENAI_API_KEY}` di `weir.yaml` |

### 5.2 `weir.yaml` (skema)
Semua bagian opsional. Entitas yang didefinisikan di file ditandai `managed_by_file = true` di DB dan **read only** di dashboard (Q5).

```yaml
server:
  data_plane_addr: ":8080"
  admin_addr: ":8081"
  public_base_url: "https://weir.example.com"   # dipakai di contoh kode UI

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
  openai:
    kind: openai
    api_key: ${OPENAI_API_KEY}
  local:
    kind: ollama
    base_url: "http://ollama:11434"
    posture: { location: "Local", zero_retention: local_only, training_use: "no" }

models:
  claude_sonnet: { provider: anthropic, model: "claude-sonnet-4-5", display_name: "Claude Sonnet", max_class: confidential, price_in_per_mtok: "3.00", price_out_per_mtok: "15.00" }
  llama_local:   { provider: local, model: "llama3.3:70b", display_name: "Llama 3.3 70B", max_class: restricted }

routes:
  chat_default: { primary: claude_sonnet, fallback: claude_haiku, timeout_ms: 30000, max_retries: 2 }
  chat_private: { primary: llama_local }

policies:
  files: ["./policies/default.yaml"]

audit:
  retention_days: 365
```

Catatan untuk agent: harga dan nama model di contoh hanya ilustrasi. Jangan hardcode harga di kode.

---

## 6. Database schema

Migrasi awal `0001_init.sql`, lalu `0002_catalog_enabled.sql` (kolom `providers.enabled` dan `routes.enabled`, `boolean not null default true`) dan `0003_app_name_reuse.sql` (unik `applications (project_id, name)` hanya untuk yang belum dihapus). Semua tabel memakai `created_at timestamptz not null default now()`.

```sql
-- enums
create type privacy_mode as enum ('monitor','balanced','strict');
create type data_class   as enum ('public','internal','confidential','restricted');
create type provider_kind as enum ('openai','anthropic','ollama','openai_compatible');
create type zdr_status   as enum ('not_set','enabled','not_available','local_only');
create type tri_state    as enum ('yes','no','unknown');
create type decision     as enum ('allowed','masked','kept_local','blocked','logged_only','rate_limited','budget_blocked','error');
create type event_kind   as enum ('request','admin');
create type key_kind     as enum ('live','test');
create type budget_action as enum ('block','alert','local');
create type health_status as enum ('unknown','healthy','slow','down');

create extension if not exists citext;

create table organization (           -- selalu satu baris
  id uuid primary key,
  name text not null,
  timezone text not null default 'UTC',
  settings jsonb not null default '{}'  -- default_mode, detector_packs, ner_enabled, retention_days
);

create table admins (
  id uuid primary key,
  email citext not null unique,
  name text not null,
  password_hash text not null,          -- argon2id encoded
  is_owner boolean not null default false,
  last_login_at timestamptz,
  disabled_at timestamptz,
  created_at timestamptz not null default now()
);

create table admin_sessions (
  id uuid primary key,
  admin_id uuid not null references admins(id) on delete cascade,
  token_hash bytea not null unique,     -- sha256 token cookie
  csrf_token text not null,
  expires_at timestamptz not null,
  created_at timestamptz not null default now()
);

create table admin_invites (
  id uuid primary key,
  email citext not null,
  token_hash bytea not null unique,
  invited_by uuid not null references admins(id),
  expires_at timestamptz not null,
  accepted_at timestamptz,
  cancelled_at timestamptz,
  created_at timestamptz not null default now()
);

create table projects (
  id uuid primary key,
  name text not null,
  default_mode privacy_mode not null default 'balanced',
  created_at timestamptz not null default now()
);

create table providers (
  id uuid primary key,
  slug text not null unique,             -- "anthropic", "local"
  kind provider_kind not null,
  base_url text,
  credentials_enc bytea,                 -- AES GCM, null untuk ollama tanpa auth
  location text not null default '',
  zero_retention zdr_status not null default 'not_set',
  training_use tri_state not null default 'unknown',
  posture_source_url text,
  posture_verified_at timestamptz,
  posture_verified_by uuid references admins(id),
  health health_status not null default 'unknown',
  health_checked_at timestamptz,
  health_latency_ms int,
  managed_by_file boolean not null default false,
  created_at timestamptz not null default now()
);

create table models (
  id uuid primary key,
  slug text not null unique,             -- "claude_sonnet"
  provider_id uuid not null references providers(id),
  provider_model text not null,          -- nama model di provider
  display_name text not null,
  max_class data_class not null default 'internal',
  price_in_per_mtok numeric(12,6),       -- null = tidak diketahui
  price_out_per_mtok numeric(12,6),
  enabled boolean not null default true,
  managed_by_file boolean not null default false,
  created_at timestamptz not null default now()
);

create table routes (
  id uuid primary key,
  name text not null unique,             -- dipakai client sebagai "model"
  primary_model_id uuid not null references models(id),
  fallback_model_id uuid references models(id),
  timeout_ms int not null default 30000,
  max_retries int not null default 2,
  managed_by_file boolean not null default false,
  created_at timestamptz not null default now()
);

create table applications (
  id uuid primary key,
  project_id uuid not null references projects(id),
  name text not null,
  mode privacy_mode not null,
  default_route_id uuid references routes(id),
  rpm_limit int,                         -- null = tanpa batas
  tpm_limit int,
  tags jsonb not null default '{}',
  token_secret_enc bytea not null,       -- secret HMAC tokenisasi, AES GCM
  token_secret_rotated_at timestamptz,
  deleted_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  unique (project_id, name)
);

create table api_keys (
  id uuid primary key,
  application_id uuid not null references applications(id),
  name text not null,
  kind key_kind not null,
  prefix text not null,                  -- 12 karakter pertama, contoh "wr_live_3f9a"
  last4 text not null,
  key_hash bytea not null unique,        -- sha256(full key)
  rpm_limit int,
  expires_at timestamptz,
  last_used_at timestamptz,
  revoked_at timestamptz,
  created_by uuid references admins(id),
  created_at timestamptz not null default now()
);

create table policy_sets (
  id uuid primary key,
  name text not null unique,             -- "default"
  active_version_id uuid,                -- fk ditambah setelah policy_versions
  created_at timestamptz not null default now()
);

create table policy_versions (
  id uuid primary key,
  policy_set_id uuid not null references policy_sets(id),
  version int not null,
  source_yaml text not null,
  rego_modules text not null default '', -- modul advanced opsional
  note text not null default '',
  status text not null check (status in ('draft','active','replaced')),
  published_by uuid references admins(id),
  published_at timestamptz,
  created_at timestamptz not null default now(),
  unique (policy_set_id, version)
);
alter table policy_sets add constraint policy_sets_active_fk
  foreign key (active_version_id) references policy_versions(id);

create table detector_overrides (       -- untuk detector bawaan
  detector_id text primary key,          -- "ID_NIK"
  enabled boolean not null default true,
  data_class data_class
);

create table custom_detectors (
  id uuid primary key,
  detector_id text not null unique,      -- "CUSTOM_MEMBER_NUMBER"
  name text not null,
  kind text not null check (kind in ('pattern','dictionary')),
  pattern text,
  words text[],
  data_class data_class not null,
  enabled boolean not null default true,
  created_at timestamptz not null default now()
);

create table budgets (
  id uuid primary key,
  scope text not null check (scope in ('application','api_key')),
  scope_id uuid not null,
  monthly_limit_usd numeric(12,6) not null,
  reset_day int not null default 1 check (reset_day between 1 and 28),
  alert_pct int not null default 80 check (alert_pct between 1 and 100),
  on_exhaust budget_action not null default 'block',
  email_alerts boolean not null default false,
  unique (scope, scope_id)
);

create table usage_daily (
  day date not null,
  api_key_id uuid not null references api_keys(id),
  application_id uuid not null references applications(id),
  model_id uuid not null references models(id),
  requests int not null default 0,
  tokens_in bigint not null default 0,
  tokens_out bigint not null default 0,
  cost_usd numeric(14,6) not null default 0,
  masked int not null default 0,
  kept_local int not null default 0,
  blocked int not null default 0,
  rate_limited int not null default 0,
  primary key (day, api_key_id, model_id)
);

create table alerts (
  id uuid primary key,
  kind text not null,                    -- budget_threshold, budget_exhausted, provider_down, restore_failed, privacy_check_failed
  severity text not null check (severity in ('info','warning','critical')),
  message text not null,                 -- tanpa data sensitif
  ref_type text, ref_id uuid,
  resolved_at timestamptz,
  created_at timestamptz not null default now()
);

create table audit_events (
  seq bigint not null,                   -- urut per chain, mulai 1
  id text not null,                      -- ULID
  ts timestamptz not null,
  kind event_kind not null,
  -- request fields
  application_id uuid, api_key_id uuid,
  end_user_hash text,
  route_name text,
  routed_model_id uuid, provider_id uuid,
  mode privacy_mode,
  data_class data_class,
  detections jsonb not null default '[]',        -- [{"type":"EMAIL","count":1}]
  output_detections jsonb not null default '[]',
  decision decision,
  matched_rules text[] not null default '{}',
  policy_version int,
  tokens_in int, tokens_out int,
  cost_usd numeric(14,6),
  latency_weir_ms int, latency_model_ms int,
  status_code int, error_code text,
  warnings text[] not null default '{}',
  -- admin fields
  admin_id uuid, action text, target_type text, target_id text, details jsonb,
  -- chain
  prev_hash bytea not null,
  hash bytea not null,
  primary key (ts, seq)
) partition by range (ts);
-- partisi bulanan dibuat otomatis oleh job (T26), plus satu partisi default.
create index on audit_events (application_id, ts desc);
create index on audit_events (decision, ts desc);
create unique index on audit_events (id, ts);
```

**Hash chain:** satu chain global per instance (MVP single org).
`hash = SHA256(prev_hash || canonical_json(event_tanpa_hash))`. Event pertama memakai `prev_hash = 32 byte nol`. `canonical_json` = JSON dengan key terurut, tanpa spasi. Penulisan event diserialisasi oleh satu goroutine writer (T25) supaya urutan `seq` dan chain konsisten.

---

## 7. Kontrak API

File `api/openapi.yaml` ditulis di T09 berdasarkan bagian ini dan menjadi sumber kebenaran untuk admin API dan privacy API. Data plane mengikuti format OpenAI.

### 7.1 Data plane (port 8080)

| Method | Path | Keterangan |
|---|---|---|
| POST | `/v1/chat/completions` | Format OpenAI. `model` = nama route (contoh `chat_default`) atau slug model. `stream: true` didukung |
| POST | `/v1/embeddings` | Format OpenAI |
| GET | `/v1/models` | Daftar route yang boleh dipakai aplikasi, format OpenAI list |
| GET | `/healthz` | Selalu 200 jika proses hidup |
| GET | `/readyz` | 200 jika DB terhubung dan policy aktif termuat |
| GET | `/metrics` | Prometheus |

Header request:
- `Authorization: Bearer wr_live_...` (wajib)
- `X-Weir-End-User` (opsional, di-hash SHA256 + salt instance sebelum disimpan)
- `X-Weir-Data-Class` (opsional, menaikkan klasifikasi minimal)

Header response: `X-Weir-Request-Id` (ULID), `X-Weir-Decision` (`allowed`, `masked`, `kept_local`, `logged_only`), `X-Weir-Data-Class`.

### 7.2 Privacy API standalone (port 8080, aktif jika `weir serve --mode=privacy` atau `privacy.standalone_api: true`)

Autentikasi memakai API key aplikasi yang sama.

```
POST /privacy/v1/scan
  req:  { "text": "..." }  atau  { "messages": [ {role, content} ] }
  resp: { "data_class": "confidential",
          "detections": [ { "type": "EMAIL", "start": 24, "end": 41, "score": 1.0, "message_index": 0 } ] }

POST /privacy/v1/transform
  req:  { "text" | "messages", "action": "tokenize" | "mask" }
  resp: { "text" | "messages", "data_class", "detections": [{type,count}],
          "mapping": { "<<EMAIL_2c91a0f3>>": "rina@contoh.co.id" } }   // hanya untuk tokenize

POST /privacy/v1/restore
  req:  { "text": "...", "mapping": { ... } }
  resp: { "text": "...", "unresolved_tokens": [] }
```
Standalone bersifat stateless: mapping dikembalikan ke pemanggil, Weir tidak menyimpannya.

### 7.3 Admin API (port 8081, prefix `/admin/v1`)

Auth: cookie session `weir_session` (HttpOnly, Secure jika HTTPS, SameSite=Lax) + header `X-CSRF-Token` untuk semua method selain GET. Paginasi cursor: `?limit=50&cursor=...` → `{ "data": [...], "next_cursor": "..." }`.

| Area | Endpoint |
|---|---|
| Setup | `GET /setup/status` → `{needs_setup}` · `POST /setup` `{setup_token, email, name, password}` |
| Auth | `POST /auth/login` · `POST /auth/logout` · `GET /auth/me` |
| Admins | `GET /admins` · `POST /admins/invites` · `DELETE /admins/invites/{id}` · `POST /admins/invites/{token}/accept` · `DELETE /admins/{id}` |
| Overview | `GET /overview?range=24h|7d|30d` → tiles, bars per jam/hari per decision, top detections, recent decisions, provider status, overhead p95 |
| Applications | `GET/POST /applications` · `GET/PATCH/DELETE /applications/{id}` |
| API keys | `GET /applications/{id}/keys` · `POST /applications/{id}/keys` (respons berisi `key` **sekali**) · `POST /keys/{id}/revoke` |
| Providers | `GET/POST /providers` · `PATCH /providers/{id}` · `POST /providers/{id}/test` · `DELETE /providers/{id}` |
| Models | `GET/POST /models` · `PATCH/DELETE /models/{id}` |
| Routes | `GET/POST /routes` · `PATCH/DELETE /routes/{id}` |
| Policies | `GET /policy-sets/default` · `GET /policy-sets/default/versions` · `GET /policy-sets/default/versions/{v}` · `PUT /policy-sets/default/draft` `{source_yaml, note}` · `POST /policy-sets/default/draft/validate` · `POST /policy-sets/default/draft/impact` (hitung ulang keputusan 24 jam terakhir, P1) · `POST /policy-sets/default/publish` `{note}` · `POST /policy-sets/default/rollback` `{version}` |
| Simulator | `POST /simulate` `{application_id, text}` → `{data_class, detections:[{type,count}], decision, matched_rules, target_model, transformed_text}` |
| Detectors | `GET /detectors` (bawaan + custom + statistik hit 24 jam) · `PATCH /detectors/{detector_id}` · `POST /detectors/custom` · `POST /detectors/custom/test` `{pattern|words, sample}` · `DELETE /detectors/custom/{id}` |
| Activity | `GET /events?application_id&data_class&decision&q&from&to&cursor` · `GET /events/{id}` · `POST /events/verify` → `{ok, checked, first_bad_seq}` · `GET /events/export.csv` |
| Usage | `GET /usage?range&application_id` → totals, per key, per hari, per model |
| Budgets | `GET /budgets` · `PUT /budgets/{scope}/{scope_id}` · `DELETE /budgets/{scope}/{scope_id}` |
| Settings | `GET /settings` (dengan flag `managed_by_file` per field) · `PATCH /settings` |
| Alerts | `GET /alerts?open=true` · `POST /alerts/{id}/resolve` |

Penamaan path admin API boleh memakai tanda hubung (`policy-sets`) karena itu bukan copy UI.

### 7.4 Format error

Data plane (kompatibel OpenAI SDK):
```json
{ "error": { "message": "Request contains credentials", "type": "weir_policy", "code": "blocked_by_policy", "param": null } }
```

| Kondisi | HTTP | `code` |
|---|---|---|
| API key salah, revoked, expired | 401 | `invalid_api_key` |
| Diblokir policy | 403 | `blocked_by_policy` |
| Route tidak ada / model tidak diizinkan untuk kelas data | 404 / 403 | `route_not_found` / `model_not_allowed_for_data` |
| Rate limit | 429 | `rate_limited` (+ header `Retry-After`) |
| Budget habis (`on_exhaust=block`) | 429 | `budget_exceeded` |
| Strict mode dan detector gagal | 503 | `privacy_check_unavailable` |
| Semua provider gagal | 502 | `upstream_unavailable` |

Admin API: `{ "error": { "code": "validation_failed", "message": "...", "fields": { "name": "Required" } } }`.

---

## 8. Spesifikasi perilaku inti

### 8.1 Detector

Setiap detector mengembalikan `[]Span{Type, Start, End, Score}` (offset byte UTF 8). Default kelas data bisa diubah di `detector_overrides`.

| ID | Pack | Metode | Kelas default |
|---|---|---|---|
| `EMAIL` | global | regex RFC 5322 sederhana | confidential |
| `PHONE` | global | regex internasional + normalisasi E.164, termasuk format Indonesia `08xx`, `+62`, `62` | confidential |
| `CREDIT_CARD` | global | 13 sampai 19 digit + Luhn, dengan prefix dan panjang penerbit (IIN), atau kata kartu di dekatnya | restricted |
| `IBAN` | global | regex + mod 97 | confidential |
| `IP_ADDRESS` | global | IPv4/IPv6 parse | internal |
| `URL_WITH_TOKEN` | global | URL yang query paramnya bernama token, key, sig, secret | confidential |
| `ID_NIK` | indonesia | 16 digit, kode provinsi 11 sampai 94, tanggal lahir valid (tanggal +40 untuk perempuan) | confidential |
| `ID_NPWP` | indonesia | 15 digit (format titik dan strip) atau 16 digit | confidential |
| `ID_KK` | indonesia | 16 digit + kata konteks "KK" / "kartu keluarga" dalam 40 karakter | confidential |
| `ID_BPJS` | indonesia | 13 digit + kata konteks "BPJS" | confidential |
| `ID_BANK_ACCOUNT` | indonesia | 10 sampai 16 digit + kata konteks (rekening, BCA, BRI, Mandiri, BNI, dll.) | confidential |
| `ID_PLATE` | indonesia | pola plat nomor (contoh `B 1234 XYZ`) | internal |
| `SECRET_*` | secrets | pola provider (AWS, GitHub, OpenAI, Anthropic, Slack, Stripe, Google), `PRIVATE_KEY` (PEM), `JWT`, `DB_CONNECTION` (URI dengan password), entropi tinggi + kata kunci | confidential |
| `HEALTH_TERMS` | global | dictionary EN + ID di `detectors/packs/health_terms_*.txt` | restricted |
| `PERSON`, `ORG`, `ADDRESS` | ner, indonesia | container NER; `PERSON` dan `ADDRESS` juga dari pola (pack indonesia) | confidential (`ORG` internal) |
| `CUSTOM_*` | custom | regex RE2 atau daftar kata | sesuai input |

Regex memakai paket `regexp` (RE2) supaya aman dari ReDoS. Pattern custom divalidasi saat disimpan.

### 8.2 Klasifikasi
1. Kelas request = kelas tertinggi dari semua deteksi dan header `X-Weir-Data-Class`.
2. **Aturan kombinasi:** jika ada `PERSON` dan sekaligus (`ID_NIK` atau `ADDRESS`) dan sekaligus kontak (`EMAIL` atau `PHONE`), kelas naik ke `restricted`.
3. Tanpa deteksi = `public`.

### 8.3 Policy DSL

```yaml
policy_set: default
policies:
  - name: block_secrets              # wajib, unik, huruf kecil + angka + underscore
    description: "Never send credentials"
    when:                            # semua kondisi harus terpenuhi (AND), isi list = OR
      direction: input               # input (default) | output
      detection: [SECRET_API_KEY, PRIVATE_KEY]
      data_class: [restricted]
      provider_kind: [openai]
      provider: [openai]             # slug provider
      provider_posture: { zero_retention: [not_set, not_available] }
      application: [claims_assistant]
    then:
      action: block                  # block | route | tokenize | mask | allow
      target: chat_private           # wajib untuk route (nama route)
      message: "Request contains credentials"
```
- Validator menolak field tidak dikenal, `action: route` tanpa `target`, target yang tidak ada, detector ID yang tidak dikenal.
- Evaluasi (Q21): policy dikonversi ke JSON dan menjadi `data.weir.policies`. Satu modul Rego tetap (`internal/modules/policy/rego/weir.rego`) menghasilkan daftar policy yang cocok. Go memilih aksi dengan prioritas **block > route > tokenize > mask > allow**. Jika beberapa policy punya aksi yang sama, yang pertama di file menang.
- Jika tidak ada policy yang cocok, pakai **aturan bawaan mode** (8.4).
- **Policy per tipe (diputuskan pemilik produk, Desember 2026).** Policy yang punya `when.detection` dan aksi `allow`, `mask` atau `tokenize` hanya mengatur nilai dari tipe yang ia sebut. Tipe lain di request yang sama mengikuti policy yang mengatur seluruh request (tanpa `when.detection`, atau aksi `route` dan `block`), dan jika tidak ada, mengikuti aturan mode (8.4). Contoh: policy `mask` untuk `PHONE` pada mode Balanced meng-mask telepon, sedangkan email di request yang sama tetap di-tokenize oleh mode. Aksi `route` dan `block` selalu berlaku untuk seluruh request, karena satu request tidak bisa pergi dua arah, dan mengalahkan aksi per tipe. Dua policy untuk tipe yang sama: aksi yang lebih kuat menang. Jika semua tipe yang terdeteksi tercakup policy per tipe dan tidak ada kelas yang dideklarasikan caller, mode tidak dipakai. Jika masih ada sisa, mode menilai seluruh request dengan kelas gabungan (sengaja lebih ketat). Batas `max_class` menganggap data sebagai Internal hanya bila semua nilai yang terdeteksi disembunyikan.
- Policy yang dipublish berlaku untuk request baru dalam waktu kurang dari 1 detik (reload in memory).

### 8.4 Perilaku mode (berlaku jika tidak ada policy yang cocok)

| Kondisi | Monitor | Balanced | Strict |
|---|---|---|---|
| public, internal | allow | allow | allow |
| confidential ke model yang `max_class` cukup | logged_only | tokenize | tokenize, **hanya jika** provider `zero_retention` = enabled atau local_only, selain itu route ke model lokal atau block |
| confidential ke model yang `max_class` kurang | logged_only | tokenize | sama seperti di atas |
| restricted | logged_only | route ke route lokal pertama yang tersedia, jika tidak ada maka block | route lokal, jika tidak ada maka block |
| detector/NER error atau timeout | allow + warning | allow + warning + alert (fail open) | 503 `privacy_check_unavailable` (fail closed) |
| output scan (P1) | log saja | tokenize ulang data baru yang tidak ada di input | sama, dengan buffer penuh sebelum kirim |

Catatan output scan (T38): Balanced dan Strict menahan stream sampai selesai, lalu memindai dan mengirim. Monitor melakukan stream langsung dan mencatat deteksi setelah akhir stream. Provider yang terputus di tengah stream pada Balanced menghasilkan 502 tanpa teks. Jawaban lebih dari 8 MiB tidak bisa ditahan: Strict menolak dengan 503, mode lain mengirim apa adanya dengan warning `output_not_checked`.

Aturan tambahan yang selalu berlaku di semua mode: model tujuan tidak boleh menerima data dengan kelas di atas `max_class` miliknya setelah transformasi. Data yang sudah ditokenisasi dihitung sebagai `internal`.

### 8.5 Tokenisasi
Ikuti `docs/blueprint.md` bagian 4.3. Spesifik:
- Token: `<<TYPE_xxxxxxxx>>`, `xxxxxxxx` = 8 karakter hex pertama dari `HMAC_SHA256(app_secret, type + "\x00" + normalized_value)`.
- Normalisasi: email huruf kecil + trim; phone ke E.164; angka identitas tanpa spasi, titik, strip; nama: trim + spasi ganda jadi satu + huruf kecil untuk hashing.
- Bentrok dalam satu request (dua nilai berbeda, token sama): perpanjang jadi 12 karakter untuk nilai kedua.
- Restore: cari pola `<<?([A-Z_]+)_([0-9a-f]{8,12})>>?` tidak peka huruf besar kecil. Token yang tidak ada di mapping dibiarkan dan dicatat di `warnings`.
- Streaming: buffer yang menahan teks sejak `<` terakhir yang belum tertutup, maksimal 64 karakter, lalu flush.

### 8.6 Pipeline request (urutan wajib)
1. Auth API key → muat application, key, mode.
2. Rate limit (key, lalu application) dan cek budget.
3. Parse body OpenAI, resolve route.
4. Scan input (semua message `content`, termasuk array content teks dan argumen tool call).
5. Klasifikasi → evaluasi policy → keputusan.
6. Transform (tokenize/mask) atau switch route atau block.
7. Kirim ke provider dengan timeout, retry (hanya untuk error 5xx dan timeout, exponential backoff 200 ms × 2^n), lalu fallback (P1).
8. Response: detokenize, scan output (P1).
9. Tulis audit event + usage (async, lewat channel; request tidak menunggu DB. Strict mode menolak di awal jika audit tidak bisa menerima event, lihat T25).
10. Metrics: `weir_requests_total{decision,data_class,route}`, `weir_overhead_seconds` histogram (waktu Weir tanpa waktu model), `weir_provider_latency_seconds{provider}`, `weir_detector_errors_total`.

### 8.7 Pemakaian Redis

Semua key memakai prefix `weir:` dan TTL, sehingga Redis bisa dikosongkan kapan saja tanpa kehilangan data penting (sumber kebenaran tetap Postgres).

| Kegunaan | Key | Isi | TTL |
|---|---|---|---|
| Rate limit request per key | `weir:rl:key:{api_key_id}` | state GCRA (redis_rate) | otomatis |
| Rate limit request per aplikasi | `weir:rl:app:{application_id}` | state GCRA | otomatis |
| Rate limit token per menit | `weir:tpm:{scope}:{id}:{menit}` | `INCRBY` token | 120 detik |
| Counter budget bulan berjalan | `weir:budget:{scope}:{id}:{periode}` | `INCRBYFLOAT` biaya USD (string desimal) | 40 hari |
| Invalidasi cache API key | channel pub/sub `weir:events` | pesan `{"type":"key_revoked","id":"..."}` | |
| Reload policy | channel pub/sub `weir:events` | pesan `{"type":"policy_published","version":N}` | |

Aturan:
- **Counter budget** di Redis dipakai untuk keputusan cepat (blokir saat habis). Saat Weir start atau key Redis hilang, counter diisi ulang dari `usage_daily` Postgres (`SET NX`).
- **Reload policy dan invalidasi key** memakai pub/sub Redis (menggantikan LISTEN/NOTIFY Postgres), supaya semua instance mendapat event yang sama.
- **Jika Redis tidak tersedia:** rate limit dan cek budget **fail open** (request tetap jalan) di semua mode, karena keduanya bukan kontrol privasi. Weir mencatat metric `weir_redis_errors_total`, warning di audit event (`warnings: ["ratelimit_unavailable"]`), dan alert `redis_down`. Cache API key lokal tetap dipakai dengan TTL 30 detik, jadi revoke paling lambat berlaku 30 detik saat Redis mati.
- `/readyz` mengembalikan 200 selama Postgres hidup, dengan body `{"redis":"down"}` jika Redis mati, supaya load balancer tidak mematikan semua instance karena Redis.

---

## 9. Interface Go utama (wajib diikuti)

```go
// internal/modules/privacy (api.go)
type Span struct { Type string; Start, End int; Score float64 }
type Detector interface {
    ID() string                // "EMAIL"
    Pack() string              // "global"
    Detect(ctx context.Context, text string) ([]Span, error)
}
type Engine interface {
    Scan(ctx context.Context, texts []string) (ScanResult, error) // gabungan semua detector aktif
}
type Tokenizer interface {
    Tokenize(text string, spans []Span, secret []byte, m Mapping) string
    Restore(text string, m Mapping) (string, []string /*unresolved*/)
}

// internal/modules/catalog/providers
type Provider interface {
    Kind() string
    Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error)
    ChatStream(ctx context.Context, req ChatRequest) (ChatStream, error)
    Embeddings(ctx context.Context, req EmbeddingsRequest) (*EmbeddingsResponse, error)
    Health(ctx context.Context) (latency time.Duration, err error)
}
type ChatStream interface { Next() (*ChatChunk, error); Close() error } // io.EOF di akhir

// internal/modules/policy (api.go)
type Input struct {
    Direction, DataClass, ProviderKind, Provider, Application, Mode string
    Detections []string
    Posture    Posture
}
type Decision struct {
    Action       string   // allow, tokenize, mask, route, block, logged_only
    TargetRoute  string
    Message      string
    MatchedRules []string
    Version      int
}
type Evaluator interface { Evaluate(ctx context.Context, in Input) (Decision, error) }

// internal/modules/audit (api.go)
type Writer interface { Write(ev Event) }          // non blocking, antre ke goroutine tunggal
type Verifier interface { Verify(ctx context.Context) (VerifyResult, error) }

// internal/modules/usage (api.go)
type Limiter interface {
    Allow(ctx context.Context, key string, limitPerMin int) (ok bool, retryAfter time.Duration, err error)
}
type BudgetCounter interface {
    Add(ctx context.Context, scope string, scopeID string, periodKey string, usd decimal.Decimal) (total decimal.Decimal, err error)
    Get(ctx context.Context, scope string, scopeID string, periodKey string) (decimal.Decimal, error)
}
```

Tipe `ChatRequest` dan `ChatResponse` mengikuti skema OpenAI Chat Completions (termasuk `tools`, `tool_choice`, `response_format`, `stream_options.include_usage`). Field yang tidak dikenal diteruskan apa adanya ke provider OpenAI compatible.

**Adapter Anthropic** mengonversi: message `system` → field `system`; `tool_calls` ↔ blok `tool_use`/`tool_result`; event streaming Anthropic (`content_block_delta`, `message_delta`) → chunk OpenAI; `usage` → `prompt_tokens`/`completion_tokens`; `stop_reason` → `finish_reason`.

**Ollama** memakai adapter OpenAI compatible ke `base_url + /v1`.

---

## 10. Task breakdown

Format: **ID · Judul** (prioritas, dependensi). Setiap task wajib menyertakan test yang disebut.

### M0 · Fondasi

**T01 · Bootstrap repository** (P0, -)
- Buat struktur folder bagian 4, `go.mod` (Q18), `Makefile` (3.4), `LICENSE` Apache 2.0, `CONTRIBUTING.md` (DCO), `SECURITY.md`, `CLAUDE.md` (bagian 13), `.golangci.yml`, `.editorconfig`.
- Buat kerangka kosong setiap modul (`api.go`, `module.go` dengan `New(Deps)`, `Routes(r)` kosong) sesuai 4.1, supaya batas modul ada sejak awal.
- **Pre wiring untuk kerja paralel:** `internal/server/wire.go` sudah memanggil `New` dan `Routes` untuk SEMUA modul, `sqlc.yaml` sudah punya entri untuk semua modul, dan `Makefile` sudah punya semua target. Task berikutnya cukup mengisi modulnya sendiri tanpa menyentuh file bersama ini.
- Konfigurasi `depguard` untuk aturan 4.2. Tambah satu test sengaja (di branch) yang melanggar aturan untuk memastikan lint benar benar gagal, lalu hapus.
- GitHub Actions: `ci.yml` menjalankan `make check` untuk push dan PR.
- Salin `blueprint.md` dan file desain ke `docs/`.
- **Selesai jika:** `make check` lulus di CI dengan program `weir version` yang mencetak versi, dan `depguard` aktif.

**T02 · Config loader** (P0, T01)
- `internal/platform/config`: struct sesuai 5.2, substitusi `${ENV}`, nilai default, validasi (referensi provider/model/route ada, mode valid, master key 32 byte).
- **Test:** table test untuk config valid, env hilang, referensi salah, field tidak dikenal (ditolak).
- **Selesai jika:** `weir serve --check-config` mencetak "Config OK" atau daftar error yang jelas.

**T03 · Crypto helpers** (P0, T01)
- `internal/platform/crypto`: `Encrypt/Decrypt` AES 256 GCM (nonce acak, format `version|nonce|ciphertext`), `HashPassword/VerifyPassword` argon2id (parameter default OWASP), `HMAC`, `RandomToken(prefix, nBytes)` base62.
- **Test:** round trip, ciphertext berbeda untuk plaintext sama, password salah ditolak.

**T04 · Database dan migrasi** (P0, T01)
- `internal/platform/db`: pool pgx, helper transaksi, embed migrasi goose, `0001_init.sql` persis bagian 6, perintah `weir migrate up|status`.
- `sqlc.yaml` dengan satu entri per modul (`queries: internal/modules/<m>/queries`, `out: internal/modules/<m>/dbgen`). Query dasar per modul sesuai tabel miliknya (4.2 poin 5).
- **Test:** integration test (testcontainers) menjalankan migrasi up dari nol dan down lalu up lagi.

**T04b · Redis client** (P0, T02)
- `internal/platform/cache`: koneksi dari `WEIR_REDIS_URL`, helper prefix `weir:`, subscriber `weir:events` dengan reconnect otomatis, metric `weir_redis_errors_total`.
- **Test:** integration test (testcontainers Redis) untuk publish/subscribe dan reconnect setelah Redis restart.

**T05 · Server skeleton** (P0, T02, T04, T04b)
- `weir serve` menjalankan migrasi otomatis sebelum mendengarkan port (menunggu Postgres maksimal 30 detik, aman untuk banyak instance karena advisory lock). `weir migrate up` tetap tersedia.
- `internal/server` + `internal/platform/httpx`: dua listener (8080, 8081), middleware request ID, recover, logging slog (tanpa body), timeout, graceful shutdown (SIGTERM, tunggu 20 detik).
- `/healthz`, `/readyz`, `/metrics` di port 8080.
- **Test:** `/readyz` 503 jika DB mati, 200 jika hidup, 200 dengan `{"redis":"down"}` jika hanya Redis yang mati.

**T06 · Sinkronisasi config ke DB** (P0, T02, T04) · modul `settings`, memanggil service `catalog` dan `policy` (bukan menulis tabel mereka langsung)
- Saat start: upsert providers, models, routes, policy file, settings dari `weir.yaml` dengan `managed_by_file = true`. Entitas file yang hilang dari config ditandai tidak aktif (bukan dihapus jika masih dirujuk).
- Buat baris `organization` dan project default jika belum ada.
- Path `policies.files` relatif terhadap folder `weir.yaml`. Field organisasi hanya ditimpa jika ditulis di file. Posture yang berubah menghapus status verifikasi. File policy yang dihapus dari config menonaktifkan versi yang dipublish dari file.
- **Test:** start dua kali tidak membuat duplikat; perubahan config ter-update.

**T07 · Admin auth dan setup** (P0, T03, T05) · modul `identity`
- Setup token (Q22): jika tabel `admins` kosong, generate token acak, simpan hash di memori, cetak sekali di log level warn.
- Endpoint setup, login, logout, me, session cookie + CSRF, lock 5 kali gagal login per email selama 15 menit.
- CLI `weir admin create --email --name` (minta password via stdin) dan `weir admin reset --email`.
- Event admin (login, logout, setup) masuk audit (stub writer dulu jika T25 belum ada, pakai interface).
- Detail: sesi 12 jam. Password 12 sampai 128 karakter. Respons setup, login, dan me: `{id, email, name, is_owner, csrf_token}`. POST tanpa sesi wajib `Content-Type: application/json`. Lock memakai Redis (`weir:login:{sha256(email)}`, TTL 15 menit) dengan cadangan in memory saat Redis mati.
- **Test:** alur setup sekali pakai, token salah ditolak, CSRF wajib, session expired.

**T08 · API key management backend** (P0, T07) · modul `apps`
- Format key: `wr_live_` atau `wr_test_` + 32 karakter base62. Simpan `sha256`, `prefix`, `last4`.
- Verifikasi key di middleware data plane dengan cache in memory 30 detik. Saat revoke, publish `key_revoked` ke Redis supaya semua instance menghapus cache saat itu juga (8.7).
- Admin endpoint applications + keys (create, list, revoke), `last_used_at` di-update maksimal sekali per menit.
- Secret tokenisasi per aplikasi dibuat saat aplikasi dibuat, terenkripsi.
- Detail: `kind` = `live|test`, `expires_at` opsional (RFC 3339). Daftar memakai cursor berurut waktu buat. Hapus aplikasi = soft delete + revoke semua key; namanya bisa dipakai lagi. Perubahan aplikasi juga mengirim `key_revoked` per key untuk membuang cache. `apps` mendapat project default lewat interface `apps.Projects` yang diimplementasi `settings`.
- **Test:** key revoked dan expired ditolak 401, key hanya dikembalikan sekali di respons create.

**T09 · OpenAPI spec** (P0, T07)
- Tulis spec OpenAPI 3.1 untuk seluruh admin API dan privacy API sesuai bagian 7, **dipecah per modul** di `api/paths/<modul>.yaml` dan `api/schemas/<modul>.yaml`, dengan `api/openapi.yaml` sebagai root yang merujuk file tersebut. `make openapi` menggabungkan (bundle) lalu generate tipe TS. Ini mencegah konflik merge saat beberapa task menambah endpoint secara paralel.
- Tambah test yang memvalidasi file spec dan memastikan setiap route chi terdaftar di spec (dan sebaliknya).
- Operasi yang belum diimplementasi ditandai `x-weir-task: Txx`. Task tersebut mengerjakan handler modulnya (termasuk task UI yang endpoint backendnya belum punya task sendiri) lalu menghapus tandanya. Test menolak tanda yang tertinggal.
- **Selesai jika:** `make openapi` menghasilkan `web/src/api/schema.d.ts`.

### M1 · Gateway core

**T10 · Tipe OpenAI dan provider OpenAI compatible** (P0, T05) · `catalog/providers`
- Tipe request/response Chat, Embeddings, Models. Adapter OpenAI compatible (dipakai OpenAI dan Ollama), non streaming dan streaming SSE.
- `base_url` untuk `openai` dan `openai_compatible` sudah termasuk path versi (contoh `https://host/v1`); untuk `ollama` alamat server, `/v1` ditambahkan otomatis. Field tak dikenal disimpan di `Extra`; varian huruf besar/kecil dari field yang dikenal dibuang.
- **Test:** mock server `httptest` yang meniru OpenAI, termasuk stream dengan `[DONE]` dan usage di chunk akhir.

**T11 · Provider Anthropic** (P0, T10)
- Konversi lengkap sesuai bagian 9, termasuk tool calls dan streaming.
- **Test:** golden test konversi request/response, mock stream Anthropic dikonversi ke chunk OpenAI yang benar.
- Catatan implementasi: adapter memakai `anthropic-version: 2026-10-21`. Versi ini menolak `temperature`/`top_p`/`top_k`, jadi parameter itu dibuang, begitu juga parameter tanpa padanan (`seed`, penalty, dll.) dan `user` (bisa berisi data pribadi). Yang mengubah bentuk hasil ditolak 400: `n` > 1, `response_format: json_object`, audio/file part, embeddings. `max_tokens` kosong diisi 16000 (non-stream) atau 64000 (stream). Blok thinking tidak diteruskan.

**T12 · Route resolver, timeout, retry** (P0, T10, T06) · modul `catalog`
- Resolve `model` dari request ke route atau model slug. Timeout per route, retry sesuai 8.6.
- Nama route menang atas slug model. Akses langsung ke model: timeout 30 detik, 2 retry. Timeout berlaku per percobaan; untuk stream berarti batas sampai chunk pertama lalu jeda antar chunk. Retry stream hanya sebelum chunk pertama. Koneksi ditolak tidak di retry (hanya 5xx dan timeout).
- **Test:** retry hanya untuk 5xx/timeout, tidak untuk 4xx; timeout dihormati.

**T13 · Handler data plane tanpa privasi** (P0, T08, T12) · `internal/gateway`
- `/v1/chat/completions` (stream dan non stream), `/v1/embeddings`, `/v1/models`, format error 7.4, header response.
- Pipeline dibuat sebagai rangkaian langkah (8.6) dengan langkah privasi berupa no op dulu.
- Error tambahan: `invalid_request` (400), `request_too_large` (413, batas 16 MiB), `upstream_rejected` (provider menjawab 400/413/422, pesan provider diteruskan ke pemanggil saja), 429 `rate_limited` dari provider. Provider 401/403 menjadi 502. `X-Weir-Data-Class` baru dikirim setelah klasifikasi ada (T24).
- **Test:** end to end dengan mock provider memakai OpenAI Go SDK sebagai client.

**T14 · Provider health check** (P0, T12) · modul `catalog`
- Goroutine per provider setiap 30 detik: panggil `Health`. Status `healthy` (<2 s), `slow` (≥2 s), `down` (gagal 3 kali berturut). Simpan ke DB, buat alert `provider_down` dan resolve saat pulih.
- **Test:** transisi status dengan mock yang lambat dan mati.
- Catatan implementasi: timeout satu cek 10 detik (dihitung gagal). Kegagalan 1 dan 2 mempertahankan status sebelumnya. Hitungan gagal ada di memori, jadi setelah restart butuh 3 gagal baru. Provider nonaktif tidak dicek dan alertnya di-resolve. `health` memakai `GET /models`; server OpenAI compatible tanpa endpoint itu akan tampil `down`. Tabel `alerts` milik `usage`: `catalog` mendefinisikan interface `Alerts`, `usage` mengimplementasikan, disambung di `wire.go`.

### M2 · Privacy engine

**T15 · Kerangka engine dan detector global** (P0, T01)
- `internal/modules/privacy`: registry detector, `Engine.Scan` paralel per detector dengan batas waktu, merge span yang tumpang tindih (ambil yang skor tertinggi, lalu yang terpanjang).
- Detector `EMAIL`, `PHONE`, `CREDIT_CARD`, `IBAN`, `IP_ADDRESS`, `URL_WITH_TOKEN`.
- **Test:** table test positif dan negatif per detector (minimal 10 kasus masing masing), termasuk teks bahasa Indonesia.
- Catatan implementasi: `Scan` hanya error jika context selesai. Detector yang timeout (2 detik per detector untuk semua teks, ditambah 2 detik per MiB), error, atau panic masuk `ScanResult.Failed`; T24 menerapkan fail open/closed dari daftar itu. Saat span tumpang tindih, yang kalah dibuang dari `Texts`: bagian di luar span pemenang tidak tertutup. Temuan yang berada utuh di dalam pemenang tetap dilaporkan di `Nested` (ditambahkan di T17). Detector dan tipe `Span` ada di `privacy/detectors`, di-alias dari `api.go`.

**T16 · Detector Indonesia** (P0, T15)
- `ID_NIK`, `ID_NPWP`, `ID_KK`, `ID_BPJS`, `ID_BANK_ACCOUNT`, `ID_PLATE` sesuai 8.1.
- **Test:** NIK dengan kode provinsi dan tanggal valid/invalid, NIK perempuan, NPWP 15 dan 16 digit, angka 16 digit tanpa konteks tidak dianggap KK.
- Catatan implementasi: kata konteks terdekat (NIK/KTP, KK, NPWP, BPJS) menentukan jenis angka identitas, dicari 40 karakter sebelum lalu sesudah angka, berhenti di angka panjang lain. NIK tanpa kata konteks skornya di bawah `CREDIT_CARD`, karena nomor kartu bisa berbentuk NIK dan kelasnya tidak boleh turun. NPWP 15/16 digit tanpa titik butuh kata NPWP. Rekening butuh kata bank, dan angka setelah Rp/IDR atau berformat ribuan diabaikan. Plat butuh kode wilayah valid dan huruf kapital.

**T17 · Detector secrets dan dictionary** (P0, T15)
- Pola secret, entropi Shannon dengan kata kunci, `PRIVATE_KEY`, `JWT`, `DB_CONNECTION`. Dictionary `HEALTH_TERMS` (daftar awal minimal 150 istilah EN + ID, dari sumber terbuka, cantumkan sumbernya di file).
- **Test:** contoh key palsu berformat benar terdeteksi, hash git biasa tidak terdeteksi.
- Catatan implementasi: ID detector secrets adalah `SECRET_API_KEY` (format provider + nilai acak setelah nama seperti password/token/api_key), `PRIVATE_KEY`, `JWT`, `DB_CONNECTION` (URI skema apa pun yang berisi password). `HEALTH_TERMS` ada di pack `global`; daftarnya (186 EN, 214 ID) disusun sendiri dari kosakata medis umum, bukan disalin dari daftar terbit, dan dicatat begitu di header file. `ScanResult.Nested` memuat temuan di dalam span yang lebih panjang (secret atau kartu di dalam URL bertoken); T19 dan T23 wajib menghitungnya untuk kelas dan policy. Scan 32 KB sekitar 10 ms (8 core), 24 ms pada teks buatan yang sangat padat nomor identitas; diperiksa lagi di T49.

**T18 · Container NER** (P0, T15)
- `/ner`: FastAPI `POST /analyze {text, language?} → {entities:[{type,start,end,score}]}`, `GET /healthz`. Presidio Analyzer + spaCy model multibahasa (pilih model resmi spaCy yang mendukung entitas orang, lokasi, organisasi). Petakan ke `PERSON`, `ORG`, `ADDRESS`.
- Client Go `ner_client.go` dengan timeout dari config, hasil error diperlakukan sesuai fail mode.
- **Test:** pytest untuk service; Go test dengan mock HTTP; satu integration test opsional (`-tags ner`).
- Catatan implementasi: model `xx_ent_wiki_sm`. `start`/`end` dari `/analyze` dihitung per karakter Unicode; client Go mengubahnya ke byte dan memecah teks panjang jadi potongan 5000 karakter, `timeout_ms` berlaku per potongan. Teks pendek digabung jadi satu panggilan (dipisah baris kosong), dan batas total NER = `timeout_ms` × (jumlah panggilan + 1), tidak dibatasi 2 detik seperti detector lain. Model ini lemah di bahasa Indonesia (sapaan terbaca nama, nama huruf kecil atau di awal kalimat sering terpotong atau lolos), jadi service membuang kata umum di pinggir entitas dan menandai yang diawali Jalan/Jl sebagai `ADDRESS`. Skor span NER dipasang 0.4 (di bawah semua pattern); span `PERSON`/`ORG`/`ADDRESS` yang kalah tumpang tindih tetap menyimpan bagian yang tidak tertutup. Belum ada benchmark akurasi.
- Perbaikan setelah review T15 sampai T18: match yang ditolak tidak menyembunyikan nilai di dalamnya; temuan tipe lain di rentang yang sama masuk `Nested`; nilai secret diambil utuh (sampai kutip penutup atau spasi), termasuk `Authorization: Basic`; spasi/strip unicode dan karakter tak terlihat dinormalisasi sebelum discan (offset tetap ke teks asli); client NER tidak memakai proxy, potongan teks saling tumpang 200 karakter, dan hasil parsial disimpan bila satu panggilan gagal (berhenti setelah 2 gagal berturut). Untuk T24: batasi jumlah scan besar yang berjalan bersamaan, karena batas waktu detector memakai waktu nyata.
- Sisa yang diketahui setelah review ketiga (tidak menghalangi): nilai secret tanpa kutip berhenti di huruf Han/Kana/Hangul; nilai yang butuh dua pembacaan sekaligus (satu karakter tak terlihat memisah label, satu lagi membelah angka) masih lolos; daftar nomor telepon berspasi cukup sering juga terbaca sebagai `CREDIT_CARD` sehingga kelasnya restricted; satu nomor bisa keluar sebagai beberapa potongan, T20 harus siap.

**T19 · Klasifikasi** (P0, T16, T17, T18)
- Mapping detector ke kelas (bawaan + `detector_overrides`), aturan kombinasi 8.2, header `X-Weir-Data-Class`.
- **Test:** semua baris tabel 8.2 dan kasus kombinasi.
- Catatan implementasi: `Service.Classify(ctx, ScanResult, floor)` mengembalikan kelas dan daftar tipe terdeteksi (termasuk `Nested`); `ParseDataClass` membaca header. Untuk T24: floor wajib lewat `ParseDataClass` (nilai tak dikenal menghasilkan `ErrUnknownDataClass`, respons HTTP nya diputuskan di T24), dan error `Classify` (kelas dari admin belum pernah terbaca) diperlakukan sebagai pemeriksaan privacy gagal sesuai mode. Kelas dari admin di cache 5 detik, pembacaan dibatasi 1 detik; task yang menulis `detector_overrides` atau custom detector (T39) sebaiknya membuang cache itu. `detector_overrides.enabled` dan custom detector belum diterapkan di engine.

**T20 · Tokenizer, masker, restore** (P0, T15)
- Sesuai 8.5. Masker: ganti dengan `[TYPE]`.
- Restore streaming: tipe `StreamRestorer` dengan `Write(chunk) string` dan `Flush() string`.
- **Test:** determinisme, konsistensi multi turn, bentrok token, restore toleran, token terpotong di 2 sampai 5 chunk, property test (`testing/quick`) bahwa `Restore(Tokenize(x)) == x`.
- Catatan implementasi: API ada di root package privacy: `Service.Tokenize/Restore`, `NewTokenizer()`, `Mask`, `NewStreamRestorer(mapping)` (`Write`, `Flush`, `Unresolved`). Ejaan berbeda dari satu nilai (mis. `0812...` dan `+62 812...`) mendapat token sama dan di-restore ke ejaan yang pertama terlihat. Token custom detector butuh `detector_id` berformat `^CUSTOM_[A-Z0-9_]+$`; T39 wajib memvalidasinya. Untuk T24: pakai satu `Mapping` per request untuk semua pesan, `secret` wajib secret aplikasi yang sudah didekripsi (kosong tidak ditolak), dan restore argumen tool call pada string hasil decode JSON atau escape nilainya, karena `Restore` menyisipkan nilai mentah dan token yang ditulis model sebagai `\u003c` tidak cocok.

**T21 · Privacy API standalone dan `pkg/privacy`** (P0, T19, T20)
- Endpoint 7.2, mode `weir serve --mode=privacy` (tanpa data plane chat).
- `pkg/privacy`: API publik `NewEngine(opts)`, `Scan`, `Tokenize`, `Restore` dengan contoh di `example_test.go`.
- **Test:** request/response sesuai spec.
- Catatan implementasi: API standalone selalu fail closed (503 `privacy_check_unavailable`) bila detector, NER, atau pembacaan kelas gagal, di semua mode (diputuskan pemilik produk, menggantikan tabel 8.4 untuk API ini). `/scan` dan `/transform` menghitung temuan `Nested`. `pkg/privacy` tidak membutuhkan database. Belum ada task pemiliknya: `privacy.detector_packs` di `weir.yaml` belum diterapkan di server, dan scan besar bersamaan belum dibatasi (T24 harus memakai pembatas yang sama untuk API ini).

**T22 · Benchmark detector** (P0, T19)
- `/bench`: generator data sintetis (nama, NIK valid, NPWP, email, telepon, alamat Indonesia, teks negatif), runner yang menghitung precision dan recall per detector, output tabel markdown.
- **Selesai jika:** `make bench` berjalan; recall detector terstruktur ≥ 98% di dataset sintetis (target blueprint bagian 10). Hasil disimpan di `docs/benchmarks.md`.
- Catatan implementasi: `make bench NER_URL=...` menulis `docs/benchmarks.md`; tanpa `NER_URL` laporan hanya dicetak. Data sintetis ditulis bersama detectornya, jadi bukan ukuran akurasi nyata. Temuan yang belum ada task pemiliknya: (1) `ADDRESS` dari NER hampir selalu hanya menutup nama jalan, nomor rumah dan kota tetap terkirim; (2) `PERSON` banyak salah deteksi pada teks Indonesia (kelas naik ke confidential tanpa perlu); (3) timestamp 13 digit dan nomor pesanan yang lolos Luhn terbaca `CREDIT_CARD`, sehingga kelasnya restricted.

**T22b · Akurasi detector Indonesia** (P0, T22, T24) · wajib sebelum T49
- Masalah (diukur di T22, lihat `docs/benchmarks.md`): `ADDRESS` tertutup penuh 0% (nomor rumah dan kota tetap terkirim); `PERSON` 6,5% tidak tertutup dan precision 20%; 18% kalimat tanpa data menghasilkan temuan; timestamp 13 digit dan nomor pesanan yang lolos Luhn terbaca `CREDIT_CARD`.
- Detector alamat Indonesia berbasis pola (Jalan/Jl/Gg, nomor, RT/RW, kelurahan, kecamatan, kota, kode pos) yang menutup alamat utuh; digabung dengan hasil NER.
- Nama: pola konteks (Bapak, Ibu, Pak, Bu, Sdr, "atas nama", "a.n.") dan saring salah deteksi NER. Evaluasi model NER Indonesia; mengganti model atau image `ner` diputuskan dengan pemilik produk dulu.
- Kartu: syarat prefix penerbit (IIN) dan panjang selain Luhn, atau kata konteks untuk yang di luar prefix; laporkan kartu yang jadi tidak terdeteksi.
- Perluas dataset `/bench`: huruf kecil, nama di awal kalimat, variasi alamat, daftar nomor telepon, dan kalimat negatif yang tidak dipakai saat menulis detector.
- **Selesai jika** (usulan, konfirmasi ke pemilik produk sebelum mulai): `ADDRESS` tertutup penuh ≥ 90%; `PERSON` recall ≥ 95% dan precision ≥ 80%; kalimat tanpa data yang memicu temuan ≤ 3%; `CREDIT_CARD` pada kalimat negatif ≤ 5 dari 3000; recall detector terstruktur tetap ≥ 98%.
- Catatan implementasi: pola nama (pack indonesia, plus daftar nama umum) dan pola alamat ditambahkan, hasil NER hanya dipangkas, kartu butuh prefix penerbit atau kata kartu. Dua target **tidak tercapai** di set tertahan: precision `PERSON` 61,2% (target 80%) dan kalimat tanpa data yang memicu temuan 7,8% (target 3%). Diterima pemilik produk (2026-12-14) karena pilihan lain membuang nama asli atau melewati batas waktu NER. Model NER Indonesia dicoba dan tidak dipakai. Rincian dan ide lanjutan di `docs/detector-accuracy.md`, dikerjakan di T22c.

**T22c · Precision nama dan salah picu** (P1, T22b)
- Turunkan salah deteksi nama tanpa menurunkan recall dan tanpa melewati `privacy.ner.timeout_ms`. Lihat `docs/detector-accuracy.md`. Mengganti model atau image `ner` diputuskan dengan pemilik produk dulu.
- **Selesai jika:** `PERSON` precision ≥ 80%, kalimat tanpa data yang memicu temuan ≤ 3%, nama di luar daftar tetap ditemukan ≥ 98%, dan nama berlabel dalam huruf kecil (mis. `nama: budi santoso`) ditemukan.

### M3 · Policy, audit, governance

**T23 · Policy DSL dan evaluator** (P0, T19) · modul `policy`
- Parser dan validator YAML (8.3), konversi ke JSON, modul `weir.rego`, `Evaluator` dengan cache prepared query, aturan mode 8.4, aturan `max_class`.
- Memuat versi aktif dari DB, reload saat publish lewat pub/sub Redis `weir:events` (8.7), plus reload berkala setiap 60 detik sebagai cadangan.
- **Test:** setiap baris tabel 8.4, prioritas aksi, validasi error, benchmark evaluasi < 1 ms p95 untuk 50 policy.
- Catatan implementasi: route "lokal" adalah route yang provider model primary nya berposture `local_only`, dipilih berurut nama. `Input` ditambah `MaxClass`, `DeclaredClass` (dari header, tidak turun oleh tokenisasi) dan `CheckFailed`; `Decision` ditambah `Code` dan `Warnings`. Tokenize/mask hanya menurunkan kelas ke `internal` bila ada deteksi. Aturan `max_class` berlaku juga di Monitor. Kondisi policy tanpa nilai ditolak. Untuk T37: route lokal dengan fallback cloud tidak boleh fallback ke cloud untuk request yang dipertahankan lokal. Untuk T43: publish harus gagal jelas bila satu policy set tidak bisa diparse, karena reload menahan semua set lama.

**T23b · Terapkan detector packs** (P1, T23, T24) · modul `privacy` dan `settings`
- Server menerapkan `detector_packs` (dari `weir.yaml` atau dashboard, aturan `managed_by_file` tetap berlaku) di gateway dan API privacy standalone.
- Pack `secrets` selalu aktif (diputuskan pemilik produk). Daftar tanpa `secrets` tetap diterima, `secrets` tetap dijalankan, dan server mencatat warning saat start. Detector di pack `secrets` juga tidak bisa dimatikan satu per satu.
- **Test:** pack yang tidak dipilih tidak mendeteksi; `secrets` tetap mendeteksi walau tidak ada di daftar atau detectornya coba dimatikan.
- Catatan implementasi: `detector_overrides.enabled` belum diterapkan ke detector mana pun. Task yang menerapkannya wajib mengecualikan pack `secrets`, dan PATCH detector harus menolak mematikannya. Library `pkg/privacy` masih bisa mematikan `secrets` lewat `Options.Packs` (belum diputuskan).

**T24 · Integrasi privasi ke pipeline** (P0, T13, T20, T23)
- Pasang langkah 4 sampai 8 di pipeline. Route switch untuk `kept_local`. Detokenisasi stream.
- **Perlu diputuskan sebelum task ini:** field tak dikenal (`Extra`, misalnya `metadata`, `prediction`), `user`, deskripsi tool, argumen `tool_calls`, dan input embeddings berupa token ID bisa membawa teks yang tidak ikut di scan.
- Header `X-Weir-Decision`.
- Keputusan (pemilik produk): semua teks discan termasuk field tak dikenal, nama field, dan angka; yang dilewati hanya konstanta API. `user` selalu dibuang. Input embeddings berupa token ID: 400 kecuali Monitor. `X-Weir-Data-Class` tak dikenal: 400. Gambar, audio, file: 400 di Strict, diteruskan dengan warning di mode lain.
- Catatan implementasi: embeddings yang harus pindah route diblokir, karena vektor model lain tidak bisa dicampur. Scan di atas 64 KB antre per slot CPU. Sisa yang diketahui: field numerik API di level atas (`seed` dll.) tidak discan; angka berbentuk eksponen lolos; `arguments` yang bukan JSON valid discan mentah sehingga escape `\u0040` bisa menyembunyikan nilai; token yang ditulis model sebagai `\u003c` di stream tidak di-restore; token tak dikenal pada stream tidak dicatat. Untuk T25/T27: simpan `ex.privacy` (kelas, tipe, jumlah, warnings, matched rules) ke audit dan usage, dan buat alert untuk fail open Balanced (8.4) yang sekarang baru warning di log.
- **Test:** e2e dengan mock provider yang memastikan provider menerima teks bertoken, client menerima teks asli, request restricted ke provider lokal, block mengembalikan 403 format OpenAI.

**T25 · Audit writer dan hash chain** (P0, T04) · modul `audit`
- Writer satu goroutine, antrean buffer 10.000, batch insert setiap 200 ms atau 500 event. Jika antrean penuh: Strict mode menolak request (503), mode lain menunggu maksimal 50 ms lalu menulis warning metric.
- Hash chain sesuai bagian 6. Perintah `weir verify-audit` dan endpoint verify.
- Job pembuatan partisi bulanan (bulan ini + 2 bulan depan) dan penghapusan sesuai `retention_days`. Penghapusan partisi lama dicatat sebagai event admin `audit_retention` berisi seq terakhir yang dihapus, supaya verify tetap bisa dimulai dari titik itu.
- **Test:** chain valid, ubah satu baris di DB lalu verify menemukan `first_bad_seq`.
- Catatan implementasi: Strict menolak dengan 503 `audit_unavailable` sebelum provider dipanggil, jika antrean penuh atau batch terakhir gagal ditulis. Tidak menunggu commit, jadi crash bisa menghilangkan event yang masih di antrean. Beberapa instance berbagi satu chain lewat advisory lock. `end_user_hash` = HMAC dari `X-End-User` dengan secret aplikasi. Batas yang diketahui: verify tidak bisa mendeteksi event **terbaru** yang dipotong dari ujung chain, dan orang dengan akses tulis DB bisa menghitung ulang seluruh chain (tidak ada kunci rahasia, sesuai bagian 6). Belum diaudit: API privacy standalone, dan alert untuk fail open Balanced (T27). `POST /events/verify` dibatasi timeout admin 30 detik; untuk chain besar pakai `weir verify-audit`. Juga tidak diaudit: request dengan API key tidak valid (401). Retensi hanya membaca `weir.yaml`; task yang membuat retensi bisa diubah dari UI harus meneruskannya ke audit. `ts` memakai jam instance, jadi jam yang jauh meleset menggeser retensi.

**T26 · Rate limiting** (P0, T08, T04b) · modul `usage`
- Rate limit request per key dan per aplikasi memakai `redis_rate` (GCRA) sesuai 8.7. Limit per token per menit: estimasi token input (panjang karakter / 4) dicek sebelum request, lalu dikoreksi dengan usage aktual setelah response.
- Fail open saat Redis mati (8.7).
- **Test:** batas tercapai menghasilkan 429 + `Retry-After`; dua instance Weir yang memakai Redis yang sama berbagi limit (integration test dengan dua server dalam satu proses test); Redis mati tidak memblokir request.
- Catatan implementasi: Prefix `rate:` dari `redis_rate` dibuang supaya semua key berawalan `weir:`. TPM dihitung per aplikasi (key tidak punya `tpm_limit`), memakai total token input dan output; estimasi hanya dari teks (gambar, audio tidak dihitung). Tanpa `usage` dari provider dipakai estimasi ditambah panjang teks jawaban (reasoning token tidak terlihat); token hanya dikembalikan jika request tidak sampai ke provider (DNS, koneksi, atau TLS gagal) atau provider menjawab dengan status error (4xx, 5xx), jadi client yang memutus koneksi, timeout, dan jawaban yang putus tetap dihitung. Dengan retry, yang menentukan adalah percobaan terakhir. Kelebihan yang baru diketahui di menit berikutnya dihitung di menit itu. Untuk T27: minta `stream_options.include_usage` supaya biaya stream akurat. Alert `redis_down` di-resolve oleh instance mana pun yang menjangkau Redis; instance yang masih putus membukanya lagi setelah 30 detik. Request yang estimasinya sendiri di atas limit selalu ditolak. Redis mati: request lolos, warning `ratelimit_unavailable` di audit, alert `redis_down`, dan Redis dibiarkan 1 detik sebelum dicoba lagi (batas 200 ms per perintah). API privacy standalone ikut limit request, tanpa TPM. `GET /v1/models` tidak dibatasi.

**T27 · Usage tracking** (P0, T24, T25) · modul `usage`
- Agregator in memory, flush ke `usage_daily` (upsert penjumlahan) setiap 10 detik dan saat shutdown.
- **Test:** angka usage sesuai jumlah request mock.
- Catatan implementasi: Flush bersifat at least once: tulis yang gagal dicoba lagi, jadi jika commit berhasil tetapi balasannya hilang, angka bisa terhitung dua kali. Jika proses crash, hitungan yang belum di-flush (sampai 10 detik) hilang. `day` memakai tanggal UTC, bukan timezone organisasi (penting untuk reset budget di T40). `cost_usd` masih 0 sampai T40. Tanpa `usage` dari provider dipakai estimasi yang sama dengan TPM. Alert `privacy_check_failed` (Balanced fail open) tidak di-resolve otomatis. Stream selalu meminta `stream_options.include_usage` ke provider; client yang tidak memintanya tidak menerima usage, dan jika provider menolak opsi itu (400 atau 422), request dikirim sekali lagi tanpa opsi tersebut. Request yang ditolak limit per menit dihitung di `rate_limited` hanya jika `model` bisa dibaca dari body berukuran maksimal 64 KiB dan route atau modelnya dikenal; selain itu tidak dihitung (tetap ada di audit). API privacy standalone tidak masuk usage.

### M4 · Dashboard inti (P0)

Untuk semua task dashboard: ikuti file desain yang disebut, gunakan data dari API, tampilkan state loading, empty, dan error. Copy sama persis dengan desain kecuali dinyatakan lain.

**T28 · Frontend scaffold** (P0, T09)
- Vite + React + TS + Tailwind + Router + TanStack Query, token warna dari desain (`#0F1B2D`, `#0B6E6E`, `#1E4FD8`, `#B42318`, `#9A4B00`, `#F6F7F9`, `#E3E6EB`, `#5B6576`), font Plex via fontsource.
- Klien API bertipe dari `schema.d.ts`, penanganan CSRF dan 401 (redirect ke Sign in).
- Struktur `app/`, `shared/`, `features/` sesuai 4.3 dengan aturan ESLint `import/no-restricted-paths`.
- **Pre wiring untuk kerja paralel:** buat folder semua fitur dengan `routes.tsx` kosong, dan `app/router.tsx` sudah mengimpor semuanya. Item sidebar sudah lengkap. Task UI berikutnya hanya mengisi foldernya sendiri.
- Komponen dasar di `shared/`: `Sidebar` (desain `Sidebar.dc.html`), `PageHeader`, `Card`, `StatTile`, `Table`, `Chip` (kelas data dan keputusan), `Dialog`, `Drawer`, `Field`, `Select`, `Toggle`, `SegmentedControl`, `CodeBlock`, `EmptyState`.
- Build frontend di-embed ke binary dan disajikan di port 8081 (`/` untuk SPA, `/admin/v1` untuk API).
- **Test:** Vitest untuk komponen dasar, `pnpm lint:copy`.

**T29 · Sign in dan Setup** (P0, T07, T28) · desain `Login.dc.html`, `Setup.dc.html`
- Setup wizard 4 langkah: setup token + akun admin (tambahan dari desain, gunakan gaya yang sama), provider, aplikasi, request pertama (status berubah saat event pertama masuk, polling 3 detik).
- Tombol Sign out ada di bagian bawah sidebar (diputuskan pemilik produk, tidak ada di desain).

**T30 · Overview dan Overview kosong** (P0, T27, T28) · backend modul `reporting`, frontend `features/overview` · desain `Main.dc.html`, `EmptyOverview.dc.html`
- Overview kosong tampil jika belum ada event request.

**T31 · Applications dan API keys** (P0, T08, T28) · desain `Applications.dc.html`, `NewApplication.dc.html`, `EditApplication.dc.html`, `CreateKey.dc.html`, `RevokeKey.dc.html`
- Catatan implementasi: angka "Protected" = (masked + kept_local + blocked) / (requests dikurangi rate_limited), 24 jam terakhir. T30 dan T36 memakai definisi yang sama.

**T32 · Providers, Models, Routes** (P0, T14, T28) · desain `Providers.dc.html`, `ConnectProvider.dc.html`, `Routes.dc.html`, `NewRoute.dc.html`
- Entitas `managed_by_file` tampil dengan label "Set in weir.yaml" dan form read only.

**T32b · Nama model di setup wizard** (P0, T29, T32) · frontend `features/setup` (diputuskan pemilik produk)
- Langkah provider mendapat satu kolom wajib "Model name". Setelah provider terhubung, wizard membuat model (`max_class` default `internal`) dan route `chat_default` memakai model itu. User tidak ditanya hal lain.
- Route `chat_default` atau model yang sudah ada (misalnya dari `weir.yaml`) dipakai apa adanya, tidak ditimpa. "Skip for now" tetap tidak membuat apa pun.
- Nama model diketik user, tidak ada daftar model yang di hardcode.
- **Selesai jika:** pada server baru tanpa `weir.yaml` untuk provider dan model, request pertama dari contoh wizard berhasil.

**T33 · Policies** (P0, T23, T28) · desain `Policies.dc.html`, `AddRule.dc.html`
- Editor Visual (form untuk field DSL umum) dan editor YAML (CodeMirror 6, mode YAML) yang tersinkron. Simpan sebagai draft.

**T34 · Detectors** (P0, T19, T28) · desain `Detectors.dc.html`
- Pack, tabel detector dengan hit 24 jam, toggle enable dan ubah kelas, panel data class.
- Pack `secrets` dan detectornya tidak punya toggle mati; tampilkan info "Secret detection is always on."

**T35 · Activity dan Event detail** (P0, T25, T28) · desain `Activity.dc.html`, `EventDetail.dc.html`
- Filter, paginasi cursor, export CSV, banner integritas (P1 isi, P0 tampilkan "Not checked yet").

**T36 · Usage, Settings, Admins** (P0, T27, T28) · desain `Usage.dc.html`, `Settings.dc.html`, `Admins.dc.html`
- Termasuk backend modul `identity` untuk `GET /admins`, undangan (buat, batal, terima), dan hapus admin (7.3). Kontraknya sudah ditulis di T09.
- Di Settings, pilihan pack `secrets` terkunci aktif dengan info "Secret detection is always on."
- Usage P0 tanpa kolom budget dan biaya (muncul setelah T40). Script `lint:copy` final.

### M5 · Lengkapi MVP (P1)

**T37 · Fallback route** (P1, T14, T24) · Jika primary `down` atau gagal setelah retry, pakai fallback **hanya jika** `max_class` fallback ≥ kelas data setelah transformasi. Restricted tidak pernah fallback ke cloud. Tampilkan di Routes.

**T38 · Output scanning** (P1, T24) · Scan output sesuai 8.4. Deteksi di output dicatat di `output_detections`.

**T39 · Custom detector** (P1, T34) · Endpoint dan UI form "Add custom pattern" + test pattern langsung. Validasi RE2 dan batas panjang pattern 500 karakter.

**T40 · Cost estimation dan budget** (P1, T27, T04b) · Biaya = token × harga model (null = tidak dihitung, tampil "No price set"). Counter bulan berjalan di Redis (8.7), diisi ulang dari `usage_daily` saat kosong. Budget per aplikasi/key: alert di `alert_pct`, aksi `on_exhaust`, reset bulanan sesuai `reset_day` dan timezone organisasi. UI: kolom biaya di Usage/Overview, desain `SetBudget.dc.html`.

**T41 · Provider data posture registry** (P1, T32) · Field posture di Connect provider dan tabel posture, dipakai policy (`provider_posture`) dan aturan Strict. Tombol "Mark as verified" mengisi `posture_verified_at/by`. Plus test kebocoran log: jalankan e2e dengan teks sampel sensitif, lalu pastikan tidak ada string sampel di log, audit, dan metrics.

**T42 · Policy simulator dan impact** (P1, T23, T33) · `POST /simulate` (desain simulator di `Policies.dc.html` dengan preview teks bertoken). Impact: evaluasi ulang draft terhadap metadata event 24 jam terakhir (deteksi dan kelas sudah tersimpan, tanpa teks).

**T43 · Policy versioning** (P1, T23, T33) · Publish, rollback, riwayat, diff YAML. Desain `PublishPolicy.dc.html`, `PolicyVersions.dc.html`.

**T44 · Hash chain di UI dan OpenTelemetry** (P1, T25, T35) · Banner integritas di Activity memanggil verify, panel Integrity di Event detail. Tracing OTel opsional via config (span tanpa atribut konten).

**T45 · Alerts** (P1, T14, T40) · Endpoint alerts, badge di sidebar dan banner di Overview untuk alert terbuka. Email alert hanya jika SMTP dikonfigurasi (opsional, boleh dilewati di MVP dengan catatan di docs).

### M6 · Rilis

**T46 · Docker dan Compose** (P0, T21) · Dockerfile multi stage (distroless/static, non root), image `ner`, `deploy/compose/docker-compose.yml` dengan `weir`, `postgres`, `redis`, `ner`, `ollama` (profile opsional), `weir.example.yaml`. **Selesai jika:** dari clone sampai request pertama < 5 menit di mesin bersih.

**T47 · E2E smoke test** (P0, T46) · `scripts/e2e.py` memakai OpenAI Python SDK terhadap compose: request biasa, request dengan email (tertokenisasi), request dengan NIK (ke lokal atau blocked), key salah, rate limit. Jalan di CI nightly.

**T48 · Dokumentasi** (P0, T46) · `README.md` (pitch, quickstart, cara ucap "weer"), `docs/install.md`, `config.md`, `api.md`, `policies.md` (DSL + contoh), `detectors.md`, `security.md` (model ancaman, apa yang disimpan dan tidak), `benchmarks.md`. Pemetaan singkat ke OWASP GenAI LLM Top 10 2026 dan UU PDP sebagai bahan, dengan disclaimer bukan nasihat hukum.

**T49 · Hardening dan rilis v0.1.0** (P0, semua) · `govulncheck`, `pnpm audit`, uji beban sederhana (`k6` atau `vegeta`) untuk target p95 overhead < 20 ms dan ≥ 500 RPS, changelog, tag, rilis image.

### M7 · Alur setup yang sederhana (diputuskan pemilik produk, 20 Desember 2026)

Tujuan: user baru hanya mengisi nama application, API key provider, dan nama model. Sisanya default yang bisa dilihat dan diubah di halaman detail application. Tidak ada perubahan skema DB.

**T50 · Endpoint connections dan route per application** (P0, T32, T31) · backend, modul baru `connect` (orkestrasi)
- Modul `connect` hanya memanggil `catalog.Service` dan `apps.Service` lewat root package. Kedua Service ditambah method yang dibutuhkan (buat dan hapus provider, model, route, application, key). Tidak ada tabel baru, tidak ada akses tabel modul lain.
- `POST /admin/v1/connections` `{application_name, provider_id | {provider_kind, api_key?, base_url?}, model, mode?}` → `{application, provider, model, route, key}`. `key` ditampilkan sekali, seperti di 7.3.
  - Provider: jika `provider_id` diberikan atau provider dengan slug yang sama (kind) sudah ada, dipakai apa adanya, kredensialnya tidak ditimpa. Respons memberi `provider_reused: true`.
  - Model: slug diturunkan dari nama model (aturan sama dengan `ensureModel` di `web/src/features/setup/api.ts`), `max_class` default `internal`. Model dengan slug sama dipakai apa adanya.
  - Route: selalu baru, satu per application, bernama sama dengan slug nama application (akhiran `-2`, `-3` bila bentrok), primary model itu, tanpa fallback, `timeout_ms` dan `max_retries` default dari config atau nilai bawaan route. `applications.default_route_id` diisi route itu.
  - Gagal di tengah: hapus yang dibuat di panggilan ini, urutan terbalik. Provider dan model yang sudah ada sebelumnya tidak disentuh. Panggilan yang sama diulang tidak membuat duplikat application.
  - Error memakai format 7.4. Tidak ada nama model, key, atau kredensial di log, audit, atau pesan error.
- `POST /admin/v1/applications/{id}/own-route` → route baru berisi salinan route default application itu, lalu `default_route_id` menunjuk ke sana. Dipakai untuk app lama yang berbagi route. Jika route sudah hanya dipakai app itu, kembalikan route yang ada.
- `GET /admin/v1/applications/{id}/setup` → `{application, route, primary_model, fallback_model, provider, route_shared_with: [nama app]}` agar halaman detail memakai satu panggilan. Provider tidak membawa kredensial.
- Audit event untuk tiap entitas yang dibuat, sama seperti endpoint biasa. OpenAPI dan `schema.d.ts` diperbarui.
- **Selesai jika:** satu panggilan pada server kosong menghasilkan application, route, key yang bisa dipakai untuk request ke gateway dengan `model` = nama route. Tes: gagal di langkah ke 3 tidak meninggalkan route atau application, provider yang sudah ada tetap utuh.
- Catatan: gateway memilih route dari field `model` di request. `default_route_id` hanya dipakai simulator. Contoh request di UI memakai nama route application.

**T51 · Setup wizard dua langkah** (P0, T50) · `ui-implementer`, frontend `features/setup`
- Wizard jadi: Create an account, lalu satu form Connect an app (nama application, provider dan API key, model), lalu kirim request tes dan tampilkan key dan contoh request. Memakai `POST /connections`. Hapus `ensureModel` dan pembuatan route dari frontend.
- Bagian "Advanced defaults" menampilkan default (max class, privacy mode, route) sebagai teks, boleh diubah. Progress dan banner Finish setup tetap bekerja untuk wizard yang terhenti.
- Dialog New application memakai `POST /connections` dengan pilihan provider yang sudah ada.

**T52 · Detail application sebagai pusat setup** (P0, T50, T51) · `ui-implementer`, frontend `features/applications`
- Halaman detail memakai `GET /applications/{id}/setup`. Section: Overview (nama, tag), Model (model utama, fallback, timeout, retry, edit route milik app ini), Provider (badge posture, ganti API key dengan peringatan "Dipakai N app lain"), Privacy (mode, max class model), API keys, Limits (RPM, TPM), Quick start (contoh request dengan nama route app).
- Route yang dipakai app lain: tampilkan "Shared with N apps" dan tombol "Use its own route" (`own-route`).
- Route `managed_by_file` read only, dengan label "Set in weir.yaml".
- Menu Routes dipindah ke grup Advanced di sidebar, tetap bisa dibuka. Menu Providers dan Models digabung menjadi satu menu Models.
- UI copy mengikuti `pnpm lint:copy`.

**T53 · Provider dan model milik application** (P0, T50) · backend, modul `connect`, `catalog`, `apps` (diputuskan pemilik produk, 20 Desember 2026)
- Prinsip: kredensial tidak dibagi antar application. Tiap application punya rantai sendiri: provider, model, route. Mengganti key di app A tidak mengubah app B, walau nilai key sama. Tidak ada perubahan skema DB.
- `POST /connections`: selalu membuat provider baru milik app, slug diturunkan dari nama app dan kind (akhiran `-2`, `-3` bila bentrok), dan model baru dengan slug unik yang memuat nama app. Slug model dan nama route berbagi ruang nama di `Resolve`, jadi cek bentrok di keduanya. `provider_id` dan `provider_reused` dihapus dari request dan respons (OpenAPI dan `schema.d.ts` ikut). `provider_kind` dan `api_key` wajib kecuali untuk provider lokal yang tidak butuh key.
- Posture (zero retention, lokasi, training use): disalin dari provider lain dengan kind yang sama bila ada, selain itu default modul `catalog`. Salinan itu tidak menandai posture sebagai terverifikasi.
- Kepemilikan: tanpa kolom baru. Provider dan model milik app dikenali dari rantai route app (`default_route_id` ke model ke provider). Respons `GET /applications/{id}/setup` ditambah `provider_shared_with: [nama app]` (kosong untuk rantai milik sendiri) dan `model_shared_with`.
- `POST /applications/{id}/own-provider`: untuk app lama yang berbagi provider. Menyalin provider (kredensial terenkripsi disalin di server, tidak pernah keluar), model, dan route app itu, lalu `default_route_id` menunjuk ke salinan. Jika rantai sudah milik sendiri, kembalikan yang ada. Menggantikan `own-route` untuk kasus ini; `own-route` tetap ada.
- Hapus application: provider, model, dan route milik app ikut dihapus, kecuali yang masih dipakai app lain (data lama). Tidak boleh menghapus entitas `managed_by_file`.
- Perbaikan dari review T50: cek nama application lebih dulu (tidak ada route sementara dan event audit sia sia pada 409). Tes tambahan: gagal di langkah key, header `no-store`, event audit created untuk tiap entitas, request gateway sungguhan dengan `model` = nama route app memakai key dari panggilan itu, `mode` tidak valid (400 dan rollback), dua app dengan kind sama tidak berbagi provider, hapus app membersihkan rantainya, hapus app tidak menghapus entitas yang masih dipakai app lain.
- Tidak ada kredensial, key, atau nama model di log, audit, dan pesan error.
- **Selesai jika:** dua panggilan `/connections` dengan key yang sama menghasilkan dua provider terpisah, dan PATCH kredensial provider app A tidak mengubah apa pun milik app B.

**T54 · UI provider milik application** (P0, T53) · `ui-implementer`, frontend `features/setup` dan `features/applications`
- Wizard dan dialog New application: hapus pemilihan provider yang sudah ada dan teks `provider_reused`. Form meminta key sendiri. Hapus peringatan "Used by N other apps" dari dialog ganti key, ganti dengan "This key is only used by this application."
- Untuk app lama yang berbagi provider: tampilkan "Shared with N apps" di section Provider dan tombol "Use its own key" (`own-provider`).
- Halaman Providers and Models: tampilkan kolom "Owned by" (nama app, atau "Shared" bila lebih dari satu). Ganti nama menu menjadi "Models".
- Perbaikan kecil dari review: petunjuk bahwa nama route mungkin diberi angka, copy `SetupBanner` ("Connect an app"), port gateway di Quick start diambil dari satu konstanta.
- UI copy mengikuti `pnpm lint:copy`.

T49 (hardening dan rilis v0.1.0) ada di M6, dan sudah selesai sebelum M7.

---

## 11. Quality gates

| Gate | Syarat |
|---|---|
| Setiap PR | `make check` lulus, test baru untuk perilaku baru, tidak ada TODO tanpa issue |
| Privasi | Test T41 (tidak ada data sensitif di log/audit/metrics) wajib lulus mulai T24 dan seterusnya |
| Coverage | modul `privacy`, `policy`, `audit` ≥ 85%. Paket lain ≥ 60% |
| Batas modul | `depguard` (backend) dan ESLint `import/no-restricted-paths` (frontend) lulus |
| Performa | Benchmark overhead (T49) dan evaluasi policy (T23) dijalankan di CI dan gagal jika regresi > 20% |
| UI | `pnpm lint:copy` (tanpa tanda hubung di copy), typecheck, Playwright smoke: login, buat aplikasi, buat key |

---

## 12. Progress tracker

```
M0  [x] T01 [x] T02 [x] T03 [x] T04 [x] T04b [x] T05 [x] T06 [x] T07 [x] T08 [x] T09
M1  [x] T10 [x] T11 [x] T12 [x] T13 [x] T14
M2  [x] T15 [x] T16 [x] T17 [x] T18 [x] T19 [x] T20 [x] T21 [x] T22 [x] T22b [x] T22c
M3  [x] T23 [x] T23b [x] T24 [x] T25 [x] T26 [x] T27
M4  [x] T28 [x] T29 [x] T30 [x] T31 [x] T32 [x] T32b [x] T33 [x] T34 [x] T35 [x] T36
M5  [x] T37 [x] T38 [x] T39 [x] T40 [x] T41 [x] T42 [x] T43 [x] T44 [x] T45
M6  [x] T46 [x] T47 [x] T48 [x] T49
M7  [x] T50 [x] T51 [x] T52 [x] T53 [x] T54
```

### 12.1 Gelombang paralel dan dependensi

Dipakai oleh `/wave`. Sebuah task **siap** jika semua dependensinya sudah dicentang di bagian 12. Gelombang di bawah adalah urutan paling awal yang mungkin; task dalam satu gelombang bisa jalan bersamaan di worktree terpisah.

| Gelombang | Task (agent) |
|---|---|
| W1 | T01 |
| W2 | T02, T03, T04, T15 |
| W3 | T04b, T06, T25, T16, T17, T18, T20 |
| W4 | T05, T19 |
| W5 | T07, T10, T21, T22, T23 |
| W6 | T08, T09, T11, T12 |
| W7 | T13, T14, T26, T28 (ui) |
| W8 | T24, T29 (ui), T31 (ui), T32 (ui), T33 (ui), T34 (ui), T35 (ui) |
| W9 | T22b, T23b, T27, T37, T38, T39, T41, T42, T43, T44 |
| W10 | T22c, T30 (ui), T32b (ui), T36 (ui), T40 |
| W11 | T45 |
| W12 | T46 |
| W13 | T47, T48 |
| W14 | T49 |
| W15 | T50 |
| W16 | T51 (ui) |
| W17 | T52 (ui) |
| W18 | T53 |
| W19 | T54 (ui) |

**Dependensi lengkap**

| Task | Butuh | Task | Butuh | Task | Butuh |
|---|---|---|---|---|---|
| T01 | | T16 | T15 | T31 | T08, T28 |
| T02 | T01 | T17 | T15 | T32 | T14, T28 |
| T03 | T01 | T18 | T15 | T33 | T23, T28 |
| T04 | T01 | T19 | T16, T17, T18 | T34 | T19, T28 |
| T04b | T02 | T20 | T15 | T35 | T25, T28 |
| T05 | T02, T04, T04b | T21 | T19, T20 | T36 | T27, T28 |
| T06 | T02, T04 | T22 | T19 | T37 | T14, T24 |
| T07 | T03, T05 | T23 | T19 | T38 | T24 |
| T08 | T07 | T24 | T13, T20, T23 | T39 | T34 |
| T09 | T07 | T25 | T04 | T40 | T27, T04b |
| T10 | T05 | T26 | T08, T04b | T41 | T32 |
| T11 | T10 | T27 | T24, T25 | T42 | T23, T33 |
| T12 | T10, T06 | T28 | T09 | T43 | T23, T33 |
| T13 | T08, T12 | T29 | T07, T28 | T44 | T25, T35 |
| T14 | T12 | T30 | T27, T28 | T45 | T14, T40 |
| T15 | T01 | T22b | T22, T24 | T46 | T21, T24, T27, T36, T45 |
| | | | | T47 | T46 |
| | | | | T48 | T46 |
| | | | | T49 | semua |
| T22c | T22b | | | | |
| T32b | T29, T32 | | | | |
| T23b | T23, T24 | | | | |
| T50 | T31, T32 | T51 | T50 | T52 | T50, T51 |
| T53 | T50 | T54 | T53, T52 | | |

**Jangan dijalankan bersamaan** (menyentuh file yang sama):
- T13 dan T26 (keduanya middleware gateway)
- T22c dan T23b (keduanya modul privacy)
- T37 dan T38 (keduanya pipeline gateway)
- T42 dan T43 (keduanya modul policy dan halaman Policies)
- T24 dan task lain yang mengubah `internal/gateway` dalam gelombang yang sama

**Saran jumlah paralel:** 3 subagent per gelombang. Naikkan ke 4 atau 5 hanya jika merge berjalan lancar. Lebih dari itu biasanya memperbanyak konflik dan biaya token tanpa mempercepat banyak.

Urutan paralel yang aman jika memakai lebih dari satu agent: jalur backend gateway (T10 sampai T14), jalur privacy (T15 sampai T22), dan jalur frontend (T28 setelah T09) bisa berjalan bersamaan.

---

## 13. Isi `CLAUDE.md` (dibuat di T01)

```markdown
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
```

---

## 14. Yang sengaja tidak masuk MVP (agar agent tidak mengerjakannya)

Gemini, vLLM, endpoint Anthropic Messages (`/v1/messages`) dan OpenAI Responses, compliance report UU PDP, model NER khusus bahasa Indonesia, Helm chart, SSO, RBAC, payload capture terenkripsi, Redis Cluster/Sentinel (MVP cukup satu Redis), multi organisasi.
