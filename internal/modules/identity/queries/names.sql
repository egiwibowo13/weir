-- name: ListAdminNames :many
select id, name from admins where id = any(sqlc.arg(ids)::uuid[]);
