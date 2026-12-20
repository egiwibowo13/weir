-- name: CreateApplication :one
insert into applications (id, project_id, name, mode, default_route_id, rpm_limit, tpm_limit, tags, token_secret_enc)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
returning *;

-- name: GetApplication :one
select * from applications where id = $1 and deleted_at is null;

-- name: ApplicationNameExists :one
select exists (select 1 from applications where name = $1 and deleted_at is null);

-- name: LockApplication :one
select * from applications where id = $1 and deleted_at is null for update;

-- name: ListApplications :many
select sqlc.embed(a),
  (select count(*) from api_keys k where k.application_id = a.id and k.revoked_at is null)::int as key_count
from applications a
where a.deleted_at is null and a.id > sqlc.arg(after)::uuid
order by a.id
limit sqlc.arg(max_rows);

-- name: CountActiveKeys :one
select count(*)::int from api_keys where application_id = $1 and revoked_at is null;

-- name: UpdateApplication :one
update applications set name = $2, mode = $3, default_route_id = $4, rpm_limit = $5, tpm_limit = $6, tags = $7,
  updated_at = $8
where id = $1
returning *;

-- name: SoftDeleteApplication :exec
update applications set deleted_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
where id = sqlc.arg(id);

-- name: CreateAPIKey :one
insert into api_keys (id, application_id, name, kind, prefix, last4, key_hash, rpm_limit, expires_at, created_by)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
returning *;

-- name: GetAPIKey :one
select * from api_keys where id = $1;

-- name: GetKeyForAuth :one
select sqlc.embed(k), sqlc.embed(a)
from api_keys k join applications a on a.id = k.application_id
where k.key_hash = $1 and k.revoked_at is null and a.deleted_at is null;

-- name: ListAPIKeys :many
select * from api_keys
where application_id = $1 and id > sqlc.arg(after)::uuid
order by id
limit sqlc.arg(max_rows);

-- name: ListKeyIDs :many
select id from api_keys where application_id = $1 and revoked_at is null;

-- name: RevokeAPIKey :execrows
update api_keys set revoked_at = sqlc.arg(now)::timestamptz where id = sqlc.arg(id) and revoked_at is null;

-- name: RevokeApplicationKeys :many
update api_keys set revoked_at = sqlc.arg(now)::timestamptz
where application_id = sqlc.arg(application_id) and revoked_at is null
returning id;

-- name: TouchAPIKey :exec
update api_keys set last_used_at = sqlc.arg(now)::timestamptz
where id = sqlc.arg(id)
  and (last_used_at is null or last_used_at < sqlc.arg(now)::timestamptz - interval '1 minute');

-- name: ListDefaultRouteUsers :many
select default_route_id::uuid as route_id, name from applications
where deleted_at is null and default_route_id is not null
order by name;

-- name: ReleaseDeletedDefaultRoute :exec
-- A deleted application must not keep a route from being removed.
update applications set default_route_id = null
where default_route_id = sqlc.arg(route_id)::uuid and deleted_at is not null;

-- name: ListApplicationModelIDs :many
select model_id from application_models where application_id = $1 order by created_at, model_id;

-- name: AddApplicationModel :exec
insert into application_models (application_id, model_id) values ($1, $2) on conflict do nothing;

-- name: RemoveApplicationModel :exec
delete from application_models where application_id = $1 and model_id = $2;
