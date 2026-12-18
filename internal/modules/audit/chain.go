package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/egiwibowo13/weir/internal/modules/audit/dbgen"
)

// The hash of an event is SHA256(prev_hash || canonical_json(event without the
// hashes)), as in plan section 6. It is computed from the stored columns, both
// when writing and when verifying.

var zeroHash = make([]byte, sha256.Size)

func chainHash(row dbgen.AuditEvent) ([]byte, error) {
	data, err := canonical(row)
	if err != nil {
		return nil, err
	}
	sum := sha256.New()
	sum.Write(row.PrevHash)
	sum.Write(data)
	return sum.Sum(nil), nil
}

// canonical is the row as JSON with sorted keys and no spaces. Empty columns are
// left out. It must come out the same after a round trip through Postgres,
// which keeps microseconds, six decimals and its own spelling of jsonb.
func canonical(row dbgen.AuditEvent) ([]byte, error) {
	out := map[string]any{
		"seq": row.Seq, "id": row.ID, "kind": row.Kind,
		"ts": row.Ts.UTC().Format(time.RFC3339Nano),
	}
	put(out, "application_id", row.ApplicationID)
	put(out, "api_key_id", row.ApiKeyID)
	put(out, "end_user_hash", row.EndUserHash)
	put(out, "route_name", row.RouteName)
	put(out, "routed_model_id", row.RoutedModelID)
	put(out, "provider_id", row.ProviderID)
	put(out, "mode", row.Mode)
	put(out, "data_class", row.DataClass)
	put(out, "decision", row.Decision)
	put(out, "policy_version", row.PolicyVersion)
	put(out, "tokens_in", row.TokensIn)
	put(out, "tokens_out", row.TokensOut)
	put(out, "latency_weir_ms", row.LatencyWeirMs)
	put(out, "latency_model_ms", row.LatencyModelMs)
	put(out, "status_code", row.StatusCode)
	put(out, "error_code", row.ErrorCode)
	put(out, "admin_id", row.AdminID)
	put(out, "action", row.Action)
	put(out, "target_type", row.TargetType)
	put(out, "target_id", row.TargetID)
	if row.CostUsd != nil {
		out["cost_usd"] = row.CostUsd.StringFixed(6)
	}
	if len(row.MatchedRules) > 0 {
		out["matched_rules"] = row.MatchedRules
	}
	if len(row.Warnings) > 0 {
		out["warnings"] = row.Warnings
	}
	for name, raw := range map[string][]byte{
		"detections": row.Detections, "output_detections": row.OutputDetections, "details": row.Details,
	} {
		if len(raw) == 0 {
			continue
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return nil, fmt.Errorf("audit: decode %s: %w", name, err)
		}
		out[name] = value
	}
	data, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("audit: encode event: %w", err)
	}
	return data, nil
}

func put[T any](out map[string]any, name string, value *T) {
	if value != nil {
		out[name] = *value
	}
}
