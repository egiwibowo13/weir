-- name: UsageTotals :one
-- Totals of the days from since to until. Priced says whether any model that was
-- used has a price, as a cost of 0 is not the same as a cost that is unknown.
select
  coalesce(sum(u.requests), 0)::bigint as requests,
  coalesce(sum(u.tokens_in), 0)::bigint as tokens_in,
  coalesce(sum(u.tokens_out), 0)::bigint as tokens_out,
  coalesce(sum(u.cost_usd), 0)::numeric as cost_usd,
  coalesce(bool_or(m.price_in_per_mtok is not null or m.price_out_per_mtok is not null), false)::bool as priced
from usage_daily u
join models m on m.id = u.model_id
where u.day >= @since::date and u.day <= @until::date
  and (sqlc.narg(application_id)::uuid is null or u.application_id = sqlc.narg(application_id)::uuid)
  and (sqlc.narg(api_key_id)::uuid is null or u.api_key_id = sqlc.narg(api_key_id)::uuid);

-- name: UsageKeys :many
select
  k.id as api_key_id, k.name, k.prefix, k.last4, k.application_id, a.name as application, k.last_used_at,
  sum(u.requests)::bigint as requests,
  sum(u.tokens_in)::bigint as tokens_in,
  sum(u.tokens_out)::bigint as tokens_out,
  sum(u.cost_usd)::numeric as cost_usd,
  coalesce(bool_or(m.price_in_per_mtok is not null or m.price_out_per_mtok is not null), false)::bool as priced,
  sum(u.masked)::bigint as masked,
  sum(u.kept_local)::bigint as kept_local,
  sum(u.blocked)::bigint as blocked,
  sum(u.rate_limited)::bigint as rate_limited
from usage_daily u
join models m on m.id = u.model_id
join api_keys k on k.id = u.api_key_id
join applications a on a.id = k.application_id
where u.day >= @since::date and u.day <= @until::date
  and (sqlc.narg(application_id)::uuid is null or u.application_id = sqlc.narg(application_id)::uuid)
  and (sqlc.narg(api_key_id)::uuid is null or u.api_key_id = sqlc.narg(api_key_id)::uuid)
group by k.id, a.id
order by requests desc, k.id;

-- name: UsageDays :many
select
  u.day,
  sum(u.requests)::bigint as requests,
  sum(u.tokens_in)::bigint as tokens_in,
  sum(u.tokens_out)::bigint as tokens_out,
  sum(u.cost_usd)::numeric as cost_usd,
  coalesce(bool_or(m.price_in_per_mtok is not null or m.price_out_per_mtok is not null), false)::bool as priced
from usage_daily u
join models m on m.id = u.model_id
where u.day >= @since::date and u.day <= @until::date
  and (sqlc.narg(application_id)::uuid is null or u.application_id = sqlc.narg(application_id)::uuid)
  and (sqlc.narg(api_key_id)::uuid is null or u.api_key_id = sqlc.narg(api_key_id)::uuid)
group by u.day
order by u.day;

-- name: UsageModels :many
select
  m.id as model_id, m.display_name as model,
  sum(u.requests)::bigint as requests,
  sum(u.tokens_in)::bigint as tokens_in,
  sum(u.tokens_out)::bigint as tokens_out,
  sum(u.cost_usd)::numeric as cost_usd,
  (m.price_in_per_mtok is not null or m.price_out_per_mtok is not null)::bool as priced
from usage_daily u
join models m on m.id = u.model_id
where u.day >= @since::date and u.day <= @until::date
  and (sqlc.narg(application_id)::uuid is null or u.application_id = sqlc.narg(application_id)::uuid)
  and (sqlc.narg(api_key_id)::uuid is null or u.api_key_id = sqlc.narg(api_key_id)::uuid)
group by m.id
order by requests desc, m.id;
