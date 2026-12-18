package gateway

import (
	"context"
	"testing"

	"github.com/egiwibowo13/weir/internal/platform/config"
)

// A route falls back only to a model that may receive the data as it is sent.
func TestFallbackRoutes(t *testing.T) {
	e := privacySetup(t, config.NER{})
	const email = "rina@contoh.co.id"
	e.cloud.failWith(500)
	e.local.failWith(500)

	for _, tt := range []struct {
		name, mode, model, content, class string
		wantStatus                        int
		spare                             bool // the fallback answered
	}{
		{"cloud falls back to cloud", "balanced", "chat_fb", "hello", "", 200, true},
		{"fallback gets tokens", "balanced", "chat_fb", "mail " + email, "", 200, true},
		{"fallback too small for the data", "balanced", "tight_fb", "mail " + email, "", 502, false},
		{"public data fits a small fallback", "balanced", "tight_fb", "hello", "", 200, true},
		{"restricted never goes to a cloud fallback", "balanced", "private_fb", "hello", "restricted", 502, false},
		{"public data may leave a local primary", "balanced", "private_fb", "hello", "", 200, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e.spare.received()
			r := e.post(t, tt.mode, "/chat/completions", chat(tt.model, tt.content), tt.class)
			sent := e.spare.received()
			if r.status != tt.wantStatus || (sent != "") != tt.spare {
				t.Fatalf("status %d, fallback called %v: %s", r.status, sent != "", r.body)
			}
			if sent != "" && containsAny(sent, email) {
				t.Error("fallback received the address")
			}
		})
	}

	// The event counts the model that answered.
	e.flush()
	var slug string
	err := e.database.Pool.QueryRow(context.Background(),
		`select m.slug from audit_events a join models m on m.id = a.routed_model_id where a.route_name = 'chat_fb' order by a.seq limit 1`).Scan(&slug)
	if err != nil || slug != "backup" {
		t.Errorf("model %q, err %v", slug, err)
	}
}

func containsAny(s string, parts ...string) bool {
	for _, p := range parts {
		for i := 0; i+len(p) <= len(s); i++ {
			if s[i:i+len(p)] == p {
				return true
			}
		}
	}
	return false
}
