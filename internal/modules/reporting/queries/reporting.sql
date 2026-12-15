-- name: HasRequestEvents :one
select exists (select 1 from audit_events where kind = 'request');

-- name: OverviewTotals :one
-- Counts of the chosen range (from since) and of the range before it. Protected
-- is masked, kept local or blocked.
select
  count(*) filter (where ts >= @since) as requests,
  count(*) filter (where ts < @since) as previous_requests,
  count(*) filter (where ts >= @since and decision in ('masked', 'kept_local', 'blocked')) as protected,
  count(*) filter (where ts < @since and decision in ('masked', 'kept_local', 'blocked')) as previous_protected,
  count(*) filter (where ts >= @since and decision = 'kept_local') as kept_local,
  count(*) filter (where ts < @since and decision = 'kept_local') as previous_kept_local,
  count(*) filter (where ts >= @since and decision = 'blocked') as blocked,
  count(*) filter (where ts < @since and decision = 'blocked') as previous_blocked,
  coalesce(sum(cost_usd) filter (where ts >= @since), 0)::numeric as cost_usd,
  count(cost_usd) filter (where ts >= @since) as priced
from audit_events
where kind = 'request' and ts >= @previous_since and ts <= @until;

-- name: OverviewTraffic :many
-- Buckets are counted from since. Rate limited requests are left out, so the
-- buckets add up to what the protected share is measured against.
select
  floor(extract(epoch from (ts - @since::timestamptz)) / @bucket_seconds::int)::int as bucket,
  count(*) filter (where decision is null or decision not in ('masked', 'kept_local', 'blocked')) as allowed,
  count(*) filter (where decision = 'masked') as masked,
  count(*) filter (where decision = 'kept_local') as kept_local,
  count(*) filter (where decision = 'blocked') as blocked
from audit_events
where kind = 'request' and ts >= @since::timestamptz and ts <= @until::timestamptz
  and decision is distinct from 'rate_limited'
group by 1
order by 1;

-- name: OverviewDetections :many
select (d.value ->> 'type')::text as type, sum((d.value ->> 'count')::bigint)::bigint as total
from audit_events e
cross join lateral jsonb_array_elements(e.detections) as d
where e.kind = 'request' and e.ts >= @since and e.ts <= @until
group by 1
order by 2 desc, 1
limit 6;

-- name: OverviewRecent :many
-- Requests refused before they were classified have no data class and are not
-- listed.
select
  e.id, e.ts, a.name as application, e.data_class, e.decision,
  coalesce(case when p.kind = 'ollama' then m.display_name || ' on Ollama' else m.display_name end, '')::text as model
from audit_events e
join applications a on a.id = e.application_id
left join models m on m.id = e.routed_model_id
left join providers p on p.id = m.provider_id
where e.kind = 'request' and e.ts <= @until and e.data_class is not null and e.decision is not null
order by e.ts desc, e.seq desc
limit 5;

-- name: OverviewOverhead :one
-- p95 of the time Weir itself added, or -1 without any request.
select coalesce(percentile_disc(0.95) within group (order by latency_weir_ms), -1)::int
from audit_events
where kind = 'request' and ts >= @since and ts <= @until
  and latency_weir_ms is not null and decision is distinct from 'rate_limited';

-- name: OverviewProviders :many
select id, slug, health, health_latency_ms
from providers
where enabled
order by slug;
