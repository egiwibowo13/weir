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

-- name: EnsurePolicySet :exec
insert into policy_sets (id, name) values ($1, $2) on conflict (name) do nothing;

-- name: LockPolicySet :one
select * from policy_sets where name = $1 for update;

-- name: GetPolicyVersion :one
select * from policy_versions where id = $1;

-- name: NextPolicyVersion :one
select (coalesce(max(version), 0) + 1)::int from policy_versions where policy_set_id = $1;

-- name: ReplacePolicyVersion :exec
update policy_versions set status = 'replaced' where id = $1;

-- name: ListFilePublishedSets :many
-- Only publishing from weir.yaml leaves published_by empty.
select s.id, s.name, v.id as version_id from policy_sets s
join policy_versions v on v.id = s.active_version_id
where v.published_by is null
for update of s;

-- name: ListActivePolicies :many
-- The default set first, as the first matching policy wins.
select s.name, v.version, v.source_yaml from policy_sets s
join policy_versions v on v.id = s.active_version_id
order by s.name <> 'default', s.name;

-- name: GetDraftPolicyVersion :one
select v.* from policy_sets s join policy_versions v on v.policy_set_id = s.id
where s.name = $1 and v.status = 'draft';

-- name: UpdateDraftPolicyVersion :one
update policy_versions set source_yaml = $2, note = $3 where id = $1
returning *;

-- name: GetPolicyVersionByNumber :one
select * from policy_versions where policy_set_id = $1 and version = $2;

-- name: ActivatePolicyVersion :one
update policy_versions
set status = 'active', note = $2, published_by = $3, published_at = $4
where id = $1
returning *;
