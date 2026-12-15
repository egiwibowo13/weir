-- name: RouteRequests24h :many
-- Requests per route name since @since. Rate limited requests never reached a route.
select route_name::text as route_name, count(*)::bigint as requests
from audit_events
where kind = 'request' and ts >= @since and ts <= @until
  and route_name is not null and decision is distinct from 'rate_limited'
group by route_name;

-- name: ModelLatencyP95 :many
-- p95 of the time the model took, per routed model, since @since.
select routed_model_id::uuid as model_id, percentile_disc(0.95) within group (order by latency_model_ms)::int as p95_ms
from audit_events
where kind = 'request' and ts >= @since and ts <= @until
  and routed_model_id is not null and latency_model_ms is not null
  and decision is distinct from 'rate_limited'
group by routed_model_id;

-- name: DetectionHits24h :many
-- Values found per detector type since @since. Counts only, as the events hold.
select (d.value ->> 'type')::text as type, sum((d.value ->> 'count')::bigint)::bigint as total
from audit_events e
cross join lateral jsonb_array_elements(e.detections) as d
where e.kind = 'request' and e.ts >= @since and e.ts <= @until
group by 1;
