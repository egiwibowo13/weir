-- name: InsertAuditEvents :copyfrom
insert into audit_events (
  seq, id, ts, kind, application_id, api_key_id, end_user_hash, route_name, routed_model_id, provider_id,
  mode, data_class, detections, output_detections, decision, matched_rules, policy_version, tokens_in, tokens_out,
  cost_usd, latency_weir_ms, latency_model_ms, status_code, error_code, warnings,
  admin_id, action, target_type, target_id, details, prev_hash, hash
) values (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25,
  $26, $27, $28, $29, $30, $31, $32
);

-- name: LockAuditChain :exec
-- Held to the end of the transaction, so that instances sharing a database
-- extend one chain.
select pg_advisory_xact_lock(hashtext('weir_audit_chain'));

-- name: GetLastChainLink :one
-- The primary key starts with ts, which never decreases along the chain.
select seq, ts, hash from audit_events order by ts desc, seq desc limit 1;

-- name: GetLastChainLinkBefore :one
select seq, hash from audit_events where ts < sqlc.arg(cutoff) order by ts desc, seq desc limit 1;

-- name: ListAuditEventsAfter :many
select * from audit_events
where ts >= sqlc.arg(after_ts) and (ts > sqlc.arg(after_ts) or seq > sqlc.arg(after_seq))
order by ts, seq
limit sqlc.arg(max_rows);

-- name: DeleteDefaultAuditEventsBefore :exec
delete from audit_events_default where ts < sqlc.arg(cutoff);

-- name: ListStoredEventIDs :many
-- Which of these events are in the chain already.
select id from audit_events where id = any(sqlc.arg(ids)::text[]) and ts >= sqlc.arg(since);

-- name: SearchAuditEvents :many
-- Newest first. The page continues below (before_ts, before_seq).
select * from audit_events
where ts >= sqlc.arg(from_ts) and ts <= sqlc.arg(to_ts)
  and ts <= sqlc.arg(before_ts) and (ts < sqlc.arg(before_ts) or seq < sqlc.arg(before_seq))
  and (sqlc.narg(application_id)::uuid is null or application_id = sqlc.narg(application_id)::uuid)
  and (sqlc.narg(data_class)::data_class is null or data_class = sqlc.narg(data_class)::data_class)
  and (sqlc.narg(decision)::decision is null or decision = sqlc.narg(decision)::decision)
  and (sqlc.narg(search)::text is null
    or starts_with(lower(id), lower(sqlc.narg(search)::text))
    or exists (select 1 from unnest(matched_rules) as rule
               where strpos(lower(rule), lower(sqlc.narg(search)::text)) > 0))
order by ts desc, seq desc
limit sqlc.arg(max_rows);

-- name: SearchAuditEventByID :many
-- A search for a whole event ID, through the (id, ts) index of each partition.
select * from audit_events
where id = sqlc.arg(id)
  and ts >= sqlc.arg(from_ts) and ts <= sqlc.arg(to_ts)
  and ts <= sqlc.arg(before_ts) and (ts < sqlc.arg(before_ts) or seq < sqlc.arg(before_seq))
  and (sqlc.narg(application_id)::uuid is null or application_id = sqlc.narg(application_id)::uuid)
  and (sqlc.narg(data_class)::data_class is null or data_class = sqlc.narg(data_class)::data_class)
  and (sqlc.narg(decision)::decision is null or decision = sqlc.narg(decision)::decision)
limit 1;

-- name: GetAuditEvent :one
select * from audit_events where id = sqlc.arg(id) limit 1;
