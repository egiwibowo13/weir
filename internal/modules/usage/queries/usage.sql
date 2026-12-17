-- name: AddDailyUsage :exec
insert into usage_daily (day, api_key_id, application_id, model_id, requests, tokens_in, tokens_out, cost_usd, masked, kept_local, blocked, rate_limited)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
on conflict (day, api_key_id, model_id) do update set
  requests = usage_daily.requests + excluded.requests,
  tokens_in = usage_daily.tokens_in + excluded.tokens_in,
  tokens_out = usage_daily.tokens_out + excluded.tokens_out,
  cost_usd = usage_daily.cost_usd + excluded.cost_usd,
  masked = usage_daily.masked + excluded.masked,
  kept_local = usage_daily.kept_local + excluded.kept_local,
  blocked = usage_daily.blocked + excluded.blocked,
  rate_limited = usage_daily.rate_limited + excluded.rate_limited;

-- name: ListDailyUsage :many
select * from usage_daily where day >= sqlc.arg(from_day) and day <= sqlc.arg(to_day)
order by day, api_key_id, model_id;

-- name: ListBudgets :many
select * from budgets order by scope, scope_id;

-- name: ListBudgetsPage :many
select * from budgets where id > sqlc.arg(after)::uuid order by id limit sqlc.arg(max)::int;

-- name: GetBudget :one
select * from budgets where scope = $1 and scope_id = $2;

-- name: DeleteBudget :execrows
delete from budgets where scope = $1 and scope_id = $2;

-- name: SpentByApplication :one
select coalesce(sum(cost_usd), 0)::numeric from usage_daily
where application_id = $1 and day >= sqlc.arg(since)::date;

-- name: SpentByKey :one
select coalesce(sum(cost_usd), 0)::numeric from usage_daily
where api_key_id = $1 and day >= sqlc.arg(since)::date;

-- name: UpsertBudget :one
insert into budgets (id, scope, scope_id, monthly_limit_usd, reset_day, alert_pct, on_exhaust, email_alerts)
values ($1, $2, $3, $4, $5, $6, $7, $8)
on conflict (scope, scope_id) do update set
  monthly_limit_usd = excluded.monthly_limit_usd, reset_day = excluded.reset_day, alert_pct = excluded.alert_pct,
  on_exhaust = excluded.on_exhaust, email_alerts = excluded.email_alerts
returning *;

-- name: CreateAlert :exec
insert into alerts (id, kind, severity, message, ref_type, ref_id) values ($1, $2, $3, $4, $5, $6);

-- name: LockAlert :exec
-- Serializes opening one alert across instances until the transaction ends.
select pg_advisory_xact_lock(hashtextextended(sqlc.arg(key)::text, 0));

-- name: HasOpenAlert :one
select exists (select 1 from alerts where kind = sqlc.arg(kind) and ref_id = sqlc.arg(ref_id)::uuid and resolved_at is null);

-- name: ListOpenAlerts :many
select * from alerts where resolved_at is null order by created_at desc, id;

-- name: ResolveAlerts :exec
update alerts set resolved_at = sqlc.arg(now)::timestamptz
where kind = sqlc.arg(kind) and ref_id = sqlc.arg(ref_id)::uuid and resolved_at is null;

-- name: ListAlertsPage :many
select * from alerts
where id > sqlc.arg(after)::uuid and (not sqlc.arg(open_only)::boolean or resolved_at is null)
order by id limit sqlc.arg(max)::int;

-- name: ResolveAlertByID :one
-- Keeps the time of an alert that is already resolved.
update alerts set resolved_at = coalesce(resolved_at, sqlc.arg(now)::timestamptz)
where id = sqlc.arg(id)::uuid
returning *;
