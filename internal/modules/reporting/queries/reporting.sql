-- name: HasRequestEvents :one
select exists (select 1 from audit_events where kind = 'request');
