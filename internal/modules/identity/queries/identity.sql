-- name: CountAdmins :one
select count(*) from admins;

-- name: CreateAdmin :one
insert into admins (id, email, name, password_hash, is_owner)
values ($1, $2, $3, $4, $5)
returning *;

-- name: GetAdminByEmail :one
select * from admins where email = $1;

-- name: GetAdmin :one
select * from admins where id = $1;

-- name: ListAdmins :many
select * from admins order by created_at, id;

-- name: TouchAdminLogin :exec
update admins set last_login_at = $2 where id = $1;

-- name: SetAdminPassword :exec
update admins set password_hash = $2 where id = $1;

-- name: CreateSession :exec
insert into admin_sessions (id, admin_id, token_hash, csrf_token, expires_at)
values ($1, $2, $3, $4, $5);

-- name: GetSessionByTokenHash :one
select s.*, a.email, a.name, a.is_owner
from admin_sessions s join admins a on a.id = s.admin_id
where s.token_hash = $1 and s.expires_at > sqlc.arg(now) and a.disabled_at is null;

-- name: DeleteSession :exec
delete from admin_sessions where id = $1;

-- name: DeleteSessionsByAdmin :exec
delete from admin_sessions where admin_id = $1;

-- name: CreateInvite :exec
insert into admin_invites (id, email, token_hash, invited_by, expires_at)
values ($1, $2, $3, $4, $5);

-- name: ListPendingInvites :many
select * from admin_invites
where accepted_at is null and cancelled_at is null and expires_at > sqlc.arg(now)
order by created_at, id;

-- name: ListActiveAdmins :many
select * from admins where disabled_at is null order by created_at, id;

-- name: CountActiveAdmins :one
select count(*) from admins where disabled_at is null;

-- name: DisableAdmin :execrows
update admins set disabled_at = sqlc.arg(now) where id = $1 and disabled_at is null;

-- name: GetInviteByTokenHash :one
select * from admin_invites where token_hash = $1 for update;

-- name: CancelInvite :execrows
update admin_invites set cancelled_at = sqlc.arg(now)
where id = $1 and accepted_at is null and cancelled_at is null;

-- name: AcceptInvite :exec
update admin_invites set accepted_at = sqlc.arg(now) where id = $1;

-- name: LockAdminCreation :exec
-- Makes "is this the first admin" safe across instances.
select pg_advisory_xact_lock(hashtext('weir.identity'));
