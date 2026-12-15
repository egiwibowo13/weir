package gateway

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/weirhq/weir/internal/platform/config"
)

func TestOutputScanning(t *testing.T) {
	e := privacySetup(t, config.NER{})
	const (
		fresh = "baru.orang@contoh.co.id"
		known = "rina@contoh.co.id"
	)
	e.cloud.mu.Lock()
	e.cloud.say = " hubungi " + fresh
	e.cloud.mu.Unlock()

	type step struct {
		mode, body string
		leaks      bool // the new value reaches the caller
		counted    int  // EMAIL detections in the audit event
	}
	ask := func(stream string) string {
		return strings.Replace(chat("chat", "halo"), `{`, `{"stream":`+stream+`,`, 1)
	}
	steps := []step{
		{"monitor", ask("false"), true, 1},
		{"monitor", ask("true"), true, 1},
		{"balanced", ask("false"), false, 1},
		{"balanced", ask("true"), false, 1},
		{"strict", ask("false"), false, 1},
		{"strict", ask("true"), false, 1},
	}
	for _, s := range steps {
		r := e.post(t, s.mode, "/chat/completions", s.body, "")
		if r.status != 200 {
			t.Fatalf("%s: %d %s", s.mode, r.status, r.body)
		}
		content, _ := read(t, r.body)
		if got := strings.Contains(content, fresh); got != s.leaks {
			t.Errorf("%s %s: new value in answer is %v, want %v", s.mode, s.body, got, s.leaks)
		}
		if !s.leaks && !anyToken.MatchString(content) {
			t.Errorf("%s: new value was not replaced with a token: %s", s.mode, content)
		}
	}

	// A value that came with the request is restored, and is not new.
	e.cloud.mu.Lock()
	e.cloud.say = ""
	e.cloud.mu.Unlock()
	r := e.post(t, "balanced", "/chat/completions", chat("chat", "mail "+known), "")
	if content, _ := read(t, r.body); !strings.Contains(content, known) {
		t.Errorf("a value of the request was not restored: %s", r.body)
	}

	e.flush()
	rows, err := e.database.Pool.Query(context.Background(), `select output_detections::text from audit_events order by seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(raw, "contoh") {
			t.Fatalf("event holds a value: %s", raw)
		}
		got = append(got, raw)
	}
	if err := rows.Err(); err != nil || len(got) != len(steps)+1 {
		t.Fatalf("%d events, %v", len(got), err)
	}
	for i, s := range steps {
		var list []struct {
			Type  string `json:"type"`
			Count int    `json:"count"`
		}
		if err := json.Unmarshal([]byte(got[i]), &list); err != nil || len(list) != 1 || list[0].Type != "EMAIL" || list[0].Count != s.counted {
			t.Errorf("event %d output_detections = %s", i+1, got[i])
		}
	}
	if last := got[len(steps)]; last != "[]" {
		t.Errorf("a value of the request was counted as new output: %s", last)
	}
}
