-- name: GetOrganization :one
select * from organization limit 1;

-- name: CreateOrganization :one
insert into organization (id, name, timezone, settings) values ($1, $2, $3, $4)
returning *;

-- name: UpdateOrganization :exec
update organization set name = $2, timezone = $3, settings = $4 where id = $1;

-- name: ListProjects :many
select * from projects order by created_at, id;

-- name: CreateProject :one
insert into projects (id, name, default_mode) values ($1, $2, $3)
returning *;

-- name: LockSettings :exec
-- Serializes instances that start together, so only one creates the rows.
select pg_advisory_xact_lock(hashtext('weir.settings'));

-- name: SetProjectMode :exec
update projects set default_mode = $2 where id = $1;
