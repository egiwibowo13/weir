-- name: UpsertProvider :one
insert into providers (id, slug, kind, base_url, credentials_enc, location, zero_retention, training_use, posture_source_url, managed_by_file, enabled)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
on conflict (slug) do update set
  kind = excluded.kind, base_url = excluded.base_url, credentials_enc = excluded.credentials_enc,
  location = excluded.location, zero_retention = excluded.zero_retention, training_use = excluded.training_use,
  posture_source_url = excluded.posture_source_url, managed_by_file = excluded.managed_by_file, enabled = excluded.enabled,
  posture_verified_at = case when (providers.location, providers.zero_retention, providers.training_use, providers.posture_source_url)
    is not distinct from (excluded.location, excluded.zero_retention, excluded.training_use, excluded.posture_source_url)
    then providers.posture_verified_at end,
  posture_verified_by = case when (providers.location, providers.zero_retention, providers.training_use, providers.posture_source_url)
    is not distinct from (excluded.location, excluded.zero_retention, excluded.training_use, excluded.posture_source_url)
    then providers.posture_verified_by end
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
insert into routes (id, name, primary_model_id, fallback_model_id, timeout_ms, max_retries, managed_by_file, enabled)
values ($1, $2, $3, $4, $5, $6, $7, $8)
on conflict (name) do update set
  primary_model_id = excluded.primary_model_id, fallback_model_id = excluded.fallback_model_id,
  timeout_ms = excluded.timeout_ms, max_retries = excluded.max_retries, managed_by_file = excluded.managed_by_file,
  enabled = excluded.enabled
returning *;

-- name: ListRoutes :many
select * from routes order by name;

-- name: DisableFileProviders :exec
update providers set enabled = false where managed_by_file and not (slug = any(sqlc.arg(keep)::text[]));

-- name: DisableFileModels :exec
update models set enabled = false where managed_by_file and not (slug = any(sqlc.arg(keep)::text[]));

-- name: DisableFileRoutes :exec
update routes set enabled = false where managed_by_file and not (name = any(sqlc.arg(keep)::text[]));

-- name: GetRouteByName :one
select * from routes where name = $1 and enabled;

-- name: GetModelTarget :one
select sqlc.embed(m), sqlc.embed(p)
from models m join providers p on p.id = m.provider_id
where m.id = $1 and m.enabled and p.enabled;

-- name: GetModelTargetBySlug :one
select sqlc.embed(m), sqlc.embed(p)
from models m join providers p on p.id = m.provider_id
where m.slug = $1 and m.enabled and p.enabled;

-- name: ListRouteNames :many
-- Only routes that can be served.
select r.name from routes r
join models m on m.id = r.primary_model_id
join providers p on p.id = m.provider_id
where r.enabled and m.enabled and p.enabled
order by r.name;

-- name: ListRouteModels :many
-- The model each servable route starts with.
select r.name, m.max_class, p.zero_retention from routes r
join models m on m.id = r.primary_model_id
join providers p on p.id = m.provider_id
where r.enabled and m.enabled and p.enabled
order by r.name;
