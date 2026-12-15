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

-- name: RequestShapes24h :many
-- Requests since @since grouped by what a policy looks at: types and counts only,
-- never content. Requests without a class or a route never reached a policy.
select application_id::uuid as application_id, mode::text as mode, route_name::text as route_name,
  data_class::text as data_class, types::text[] as types, count(*)::bigint as total
from (
  select e.application_id, e.mode, e.route_name, e.data_class,
    coalesce((select array_agg(distinct d.value ->> 'type' order by d.value ->> 'type')
      from jsonb_array_elements(e.detections) as d), '{}'::text[]) as types
  from audit_events e
  where e.kind = 'request' and e.ts >= @since and e.ts <= @until
    and e.decision in ('allowed', 'masked', 'kept_local', 'blocked', 'logged_only')
    and e.application_id is not null and e.mode is not null
    and e.data_class is not null and e.route_name is not null
) shapes
group by application_id, mode, route_name, data_class, types;
