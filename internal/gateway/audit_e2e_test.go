package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/platform/config"
)

// Every request leaves one event with types and counts, and never a value.
func TestRequestsAreAudited(t *testing.T) {
	e := privacySetup(t, config.NER{})
	const email, key = "rahasia.budi@example.com", "AKIAIOSFODNN7EXAMPLE"
	send := func(mode, body string) reply { return e.post(t, mode, "/chat/completions", body, "") }

	if got := send("balanced", chat("chat", "kirim ke "+email+" dan "+email)); got.status != 200 {
		t.Fatalf("%d %s", got.status, got.body)
	}
	if got := send("strict", chat("chat", "kunci saya "+key)); got.status != 403 {
		t.Fatalf("%d %s", got.status, got.body)
	}
	if got := send("monitor", `{"model":"chat","stream":true,"messages":[{"role":"user","content":"halo"}]}`); got.status != 200 {
		t.Fatalf("%d %s", got.status, got.body)
	}
	if got := send("strict", `{"model":"tidak-ada","messages":[{"role":"user","content":"halo"}]}`); got.status != 404 {
		t.Fatalf("%d %s", got.status, got.body)
	}
	e.flush()

	rows, err := e.database.Pool.Query(context.Background(), `select to_jsonb(a) from audit_events a order by seq`)
	if err != nil {
		t.Fatal(err)
	}
	var events []map[string]any
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{email, key, "rahasia", "kirim ke", "kunci saya", "halo"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("event %d holds request content", len(events)+1)
			}
		}
		var event map[string]any
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil || len(events) != 4 {
		t.Fatalf("%d events, %v", len(events), err)
	}

	for i, want := range []struct {
		decision, mode, class, code string
		status                      float64
		detections                  string
	}{
		{"masked", "balanced", "confidential", "", 200, `[{"count":2,"type":"EMAIL"}]`},
		{"blocked", "strict", "confidential", "blocked_by_policy", 403, `[{"count":1,"type":"SECRET_API_KEY"}]`},
		{"allowed", "monitor", "public", "", 200, `[]`},
		{"error", "strict", "", "route_not_found", 404, `[]`},
	} {
		got := events[i]
		detections, _ := json.Marshal(got["detections"])
		class, _ := got["data_class"].(string)
		code, _ := got["error_code"].(string)
		if got["decision"] != want.decision || got["mode"] != want.mode || class != want.class || code != want.code ||
			got["status_code"] != want.status || string(detections) != want.detections {
			t.Errorf("event %d: %v", i+1, got)
		}
		if got["application_id"] == nil || got["api_key_id"] == nil || got["latency_weir_ms"] == nil || got["kind"] != "request" {
			t.Errorf("event %d misses fields: %v", i+1, got)
		}
	}
	if events[0]["route_name"] != "chat" || events[0]["provider_id"] == nil || events[0]["latency_model_ms"] == nil {
		t.Errorf("target: %v", events[0])
	}
	result, err := audit.New(audit.Deps{DB: e.database}).Service().Verify(context.Background())
	if err != nil || !result.OK || result.Checked != 4 {
		t.Errorf("verify: %+v %v", result, err)
	}
}

type deadTrail struct{ strict []bool }

func (d *deadTrail) Reserve(_ context.Context, strict bool) (audit.Slot, error) {
	d.strict = append(d.strict, strict)
	return nil, audit.ErrUnavailable
}

// Strict mode refuses what cannot be recorded, before anything else is done.
func TestStrictNeedsTheAuditTrail(t *testing.T) {
	trail := &deadTrail{}
	g := New(Deps{Audit: trail})
	for _, mode := range []string{"strict", ""} {
		ex := &exchange{principal: apps.Principal{Mode: mode}, req: httptest.NewRequest(http.MethodPost, "/", nil)}
		rec := httptest.NewRecorder()
		if _, ok := g.begin(rec, ex); ok || rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), codeAuditUnavailable) {
			t.Errorf("%q: %v %d %s", mode, ok, rec.Code, rec.Body)
		}
	}
	for _, strict := range trail.strict {
		if !strict {
			t.Error("strict mode did not ask strictly")
		}
	}
}

func TestEndUserIsHashedPerApplication(t *testing.T) {
	a := endUserHash([]byte("one"), "user-7")
	if a == "" || a == endUserHash([]byte("two"), "user-7") || strings.Contains(a, "user-7") ||
		endUserHash(nil, "user-7") != "" || endUserHash([]byte("one"), "") != "" {
		t.Error("unexpected hashes")
	}
}

// With the trail failing, a Strict request does not reach the provider.
func TestStrictRequestStopsWhenAuditFails(t *testing.T) {
	e := privacySetup(t, config.NER{})
	if _, err := e.database.Pool.Exec(context.Background(), `alter table audit_events rename to audit_events_gone`); err != nil {
		t.Fatal(err)
	}
	// The first batch that fails turns the trail off for Strict mode.
	var got reply
	for deadline := time.Now().Add(10 * time.Second); got.status != http.StatusServiceUnavailable; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("still %d %s", got.status, got.body)
		}
		got = e.post(t, "strict", "/chat/completions", chat("chat", "halo"), "")
	}
	e.cloud.received() // forget the requests accepted before the failure
	got = e.post(t, "strict", "/chat/completions", chat("chat", "halo"), "")
	if got.status != 503 || !strings.Contains(got.body, codeAuditUnavailable) || e.cloud.received() != "" {
		t.Errorf("%d %s", got.status, got.body)
	}
	if got := e.post(t, "balanced", "/chat/completions", chat("chat", "halo"), ""); got.status != 200 {
		t.Errorf("balanced: %d %s", got.status, got.body)
	}
}
