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
