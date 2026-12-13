-- +goose Up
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
  kind text not null,                    -- budget_threshold, budget_exhausted, provider_down, restore_failed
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

-- Catches rows outside the monthly partitions.
create table audit_events_default partition of audit_events default;

-- +goose Down
alter table policy_sets drop constraint policy_sets_active_fk;
drop table audit_events;
drop table alerts;
drop table usage_daily;
drop table budgets;
drop table custom_detectors;
drop table detector_overrides;
drop table policy_versions;
drop table policy_sets;
drop table api_keys;
drop table applications;
drop table routes;
drop table models;
drop table providers;
drop table projects;
drop table admin_invites;
drop table admin_sessions;
drop table admins;
drop table organization;
drop type health_status;
drop type budget_action;
drop type key_kind;
drop type event_kind;
drop type decision;
drop type tri_state;
drop type zdr_status;
drop type provider_kind;
drop type data_class;
drop type privacy_mode;
drop extension if exists citext;
