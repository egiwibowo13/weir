-- name: UpsertProvider :one
insert into providers (id, slug, kind, base_url, credentials_enc, location, zero_retention, training_use, posture_source_url, managed_by_file)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
on conflict (slug) do update set
  kind = excluded.kind, base_url = excluded.base_url, credentials_enc = excluded.credentials_enc,
  location = excluded.location, zero_retention = excluded.zero_retention, training_use = excluded.training_use,
  posture_source_url = excluded.posture_source_url, managed_by_file = excluded.managed_by_file
returning *;

-- name: ListProviders :many
select * from providers order by slug;

-- name: SetProviderHealth :exec
update providers set health = $2, health_checked_at = $3, health_latency_ms = $4 where id = $1;

-- name: UpsertModel :one
insert into models (id, slug, provider_id, provider_model, display_name, max_class, price_in_per_mtok, price_out_per_mtok, enabled, managed_by_file)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
on conflict (slug) do update set
  provider_id = excluded.provider_id, provider_model = excluded.provider_model, display_name = excluded.display_name,
  max_class = excluded.max_class, price_in_per_mtok = excluded.price_in_per_mtok,
  price_out_per_mtok = excluded.price_out_per_mtok, enabled = excluded.enabled, managed_by_file = excluded.managed_by_file
returning *;

-- name: ListModels :many
select * from models order by slug;

-- name: UpsertRoute :one
insert into routes (id, name, primary_model_id, fallback_model_id, timeout_ms, max_retries, managed_by_file)
values ($1, $2, $3, $4, $5, $6, $7)
on conflict (name) do update set
  primary_model_id = excluded.primary_model_id, fallback_model_id = excluded.fallback_model_id,
  timeout_ms = excluded.timeout_ms, max_retries = excluded.max_retries, managed_by_file = excluded.managed_by_file
returning *;

-- name: ListRoutes :many
select * from routes order by name;
