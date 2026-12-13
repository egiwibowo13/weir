-- name: CreateApplication :one
insert into applications (id, project_id, name, mode, default_route_id, rpm_limit, tpm_limit, tags, token_secret_enc)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
returning *;

-- name: GetApplication :one
select * from applications where id = $1 and deleted_at is null;

-- name: ListApplications :many
select * from applications where deleted_at is null order by name, id;

-- name: SoftDeleteApplication :exec
update applications set deleted_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
where id = sqlc.arg(id);

-- name: CreateAPIKey :one
insert into api_keys (id, application_id, name, kind, prefix, last4, key_hash, rpm_limit, expires_at, created_by)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
returning *;

-- name: GetAPIKeyByHash :one
select * from api_keys where key_hash = $1;

-- name: ListAPIKeys :many
select * from api_keys where application_id = $1 order by created_at, id;

-- name: RevokeAPIKey :execrows
update api_keys set revoked_at = sqlc.arg(now)::timestamptz where id = sqlc.arg(id) and revoked_at is null;

-- name: TouchAPIKey :exec
update api_keys set last_used_at = sqlc.arg(now)::timestamptz
where id = sqlc.arg(id)
  and (last_used_at is null or last_used_at < sqlc.arg(now)::timestamptz - interval '1 minute');
