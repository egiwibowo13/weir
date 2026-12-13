-- name: CreatePolicySet :one
insert into policy_sets (id, name) values ($1, $2)
returning *;

-- name: GetPolicySetByName :one
select * from policy_sets where name = $1;

-- name: SetActivePolicyVersion :exec
update policy_sets set active_version_id = $2 where id = $1;

-- name: CreatePolicyVersion :one
insert into policy_versions (id, policy_set_id, version, source_yaml, rego_modules, note, status, published_by, published_at)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
returning *;

-- name: ListPolicyVersions :many
select * from policy_versions where policy_set_id = $1 order by version desc;

-- name: GetActivePolicyVersion :one
select v.* from policy_sets s join policy_versions v on v.id = s.active_version_id
where s.name = $1;
