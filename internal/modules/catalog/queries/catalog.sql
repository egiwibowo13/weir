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

-- name: ProviderAddressTaken :one
-- Whether a provider of this kind has this address, ignoring case and a closing slash.
select exists (
  select 1 from providers
  where kind = $1 and base_url is not null
    and lower(rtrim(base_url, '/')) = lower(rtrim(sqlc.arg(base_url)::text, '/'))
);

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

-- name: GetModelTargetForApplication :one
-- A model by slug or by the name its provider uses, among the models an
-- application was given and the models of its default route. The slug wins.
select sqlc.embed(m), sqlc.embed(p)
from models m join providers p on p.id = m.provider_id
where (m.slug = sqlc.arg(name)::text or m.provider_model = sqlc.arg(name)::text)
  and m.enabled and p.enabled
  and (
    m.id = any(sqlc.arg(allowed)::uuid[])
    or m.id in (select r.primary_model_id from routes r where r.id = sqlc.narg(route)::uuid)
    or m.id in (select r.fallback_model_id from routes r where r.id = sqlc.narg(route)::uuid)
  )
order by (m.slug = sqlc.arg(name)::text) desc, m.created_at, m.slug
limit 1;

-- name: ListRouteNames :many
-- Only routes that can be served.
select r.name from routes r
join models m on m.id = r.primary_model_id
join providers p on p.id = m.provider_id
where r.enabled and m.enabled and p.enabled
order by r.name;

-- name: GetRouteName :one
-- Only a route that can be served.
select r.name from routes r
join models m on m.id = r.primary_model_id
join providers p on p.id = m.provider_id
where r.id = $1 and r.enabled and m.enabled and p.enabled;

-- name: ListRouteModels :many
-- The model each servable route starts with.
select r.name, m.max_class, p.zero_retention from routes r
join models m on m.id = r.primary_model_id
join providers p on p.id = m.provider_id
where r.enabled and m.enabled and p.enabled
order by r.name;

-- Admin API. Lists page over UUID v7 IDs.

-- name: PageProviders :many
select * from providers where id > sqlc.arg(after)::uuid order by id limit sqlc.arg(max_rows);

-- name: GetProvider :one
select * from providers where id = $1;

-- name: GetProviderBySlug :one
select * from providers where slug = $1;

-- name: GetProviderByKind :one
-- A provider of this kind, a verified posture first.
select * from providers where kind = $1 order by posture_verified_at is null, id limit 1;

-- name: ListRouteChains :many
select r.id as route_id, r.primary_model_id, r.fallback_model_id,
  pm.provider_id as primary_provider_id, fm.provider_id as fallback_provider_id
from routes r
join models pm on pm.id = r.primary_model_id
left join models fm on fm.id = r.fallback_model_id;

-- name: GetModelBySlug :one
select * from models where slug = $1;

-- name: GetRoute :one
select * from routes where id = $1;

-- name: LockProvider :one
select * from providers where id = $1 for update;

-- name: CreateProvider :one
insert into providers (id, slug, kind, base_url, credentials_enc, location, zero_retention, training_use, posture_source_url,
  posture_verified_at, posture_verified_by)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
returning *;

-- name: UpdateProvider :one
update providers set base_url = $2, credentials_enc = $3, location = $4, zero_retention = $5, training_use = $6,
  posture_source_url = $7, posture_verified_at = $8, posture_verified_by = $9, enabled = $10
where id = $1
returning *;

-- name: DeleteProvider :exec
delete from providers where id = $1;

-- name: PageModels :many
select * from models where id > sqlc.arg(after)::uuid order by id limit sqlc.arg(max_rows);

-- name: GetModel :one
select * from models where id = $1;

-- name: LockModel :one
select * from models where id = $1 for update;

-- name: CreateModel :one
insert into models (id, slug, provider_id, provider_model, display_name, max_class, price_in_per_mtok, price_out_per_mtok)
values ($1, $2, $3, $4, $5, $6, $7, $8)
returning *;

-- name: UpdateModel :one
update models set provider_model = $2, display_name = $3, max_class = $4, price_in_per_mtok = $5,
  price_out_per_mtok = $6, enabled = $7
where id = $1
returning *;

-- name: DeleteModel :exec
delete from models where id = $1;

-- name: PageRoutes :many
select * from routes where id > sqlc.arg(after)::uuid order by id limit sqlc.arg(max_rows);

-- name: LockRoute :one
select * from routes where id = $1 for update;

-- name: CreateRoute :one
insert into routes (id, name, primary_model_id, fallback_model_id, timeout_ms, max_retries)
values ($1, $2, $3, $4, $5, $6)
returning *;

-- name: UpdateRoute :one
update routes set primary_model_id = $2, fallback_model_id = $3, timeout_ms = $4, max_retries = $5, enabled = $6
where id = $1
returning *;

-- name: DeleteRoute :exec
delete from routes where id = $1;

-- Route names and model slugs share one namespace, as apps send either one as
-- the model name. The lock holds until the transaction ends.

-- name: LockName :exec
select pg_advisory_xact_lock(hashtextextended(sqlc.arg(name)::text, 0));

-- name: ModelSlugExists :one
select exists (select 1 from models where slug = $1);

-- name: RouteNameExists :one
select exists (select 1 from routes where name = $1);
