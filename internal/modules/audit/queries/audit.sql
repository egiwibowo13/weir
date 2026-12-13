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

-- name: GetLastChainLink :one
select seq, hash from audit_events order by seq desc limit 1;

-- name: ListAuditEventsBySeq :many
select * from audit_events where seq >= sqlc.arg(from_seq) order by seq limit sqlc.arg(max_rows);
