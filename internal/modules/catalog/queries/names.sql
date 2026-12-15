-- name: ListModelNames :many
-- Disabled models are included, as past requests still name them.
select id, display_name from models where id = any(sqlc.arg(ids)::uuid[]);

-- name: ListProviderNames :many
select id, slug from providers where id = any(sqlc.arg(ids)::uuid[]);
