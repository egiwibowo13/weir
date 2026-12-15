-- name: ListApplicationNames :many
-- Deleted applications are included, as their history stays.
select id, name from applications where id = any(sqlc.arg(ids)::uuid[]);

-- name: ListKeyLabels :many
select id, name, last4 from api_keys where id = any(sqlc.arg(ids)::uuid[]);
