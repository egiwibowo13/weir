package gateway

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/platform/config"
)

// set chooses what the provider adds to its answers.
func (e *echo) set(say, args string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.say, e.sayArgs = say, args
}

type outputEvent struct {
	counts   map[string]int
	warnings []string
	code     string
}

// outputEvents reads the audit events in order, once the writer is flushed.
func outputEvents(t *testing.T, e *privacyEnv) []outputEvent {
	t.Helper()
	e.flush()
	rows, err := e.database.Pool.Query(context.Background(),
		`select output_detections::text, warnings, coalesce(error_code, '') from audit_events order by seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []outputEvent
	for rows.Next() {
		var raw, code string
		var warnings []string
		if err := rows.Scan(&raw, &warnings, &code); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(raw, "contoh") {
			t.Fatalf("event holds a value: %s", raw)
		}
		var list []struct {
			Type  string `json:"type"`
			Count int    `json:"count"`
		}
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			t.Fatal(err)
		}
		counts := map[string]int{}
		for _, d := range list {
			counts[d.Type] = d.Count
		}
		out = append(out, outputEvent{counts, warnings, code})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOutputScanning(t *testing.T) {
	e := privacySetup(t, config.NER{})
	const (
		fresh     = "baru.orang@contoh.co.id"
		freshArgs = "args.baru@contoh.co.id"
		known     = "rina@contoh.co.id"
		key       = "AKIAABCDEFGHIJKLMNOP"
	)
	e.cloud.set(" hubungi "+fresh+" kunci "+key, freshArgs)

	type step struct {
		mode, body string
		leaks      bool // the new values reach the caller
	}
	ask := func(stream string) string {
		return strings.Replace(chat("chat", "halo"), `{`, `{"stream":`+stream+`,`, 1)
	}
	steps := []step{
		{"monitor", ask("false"), true},
		{"monitor", ask("true"), true},
		{"balanced", ask("false"), false},
		{"balanced", ask("true"), false},
		{"strict", ask("false"), false},
		{"strict", ask("true"), false},
	}
	for _, s := range steps {
		r := e.post(t, s.mode, "/chat/completions", s.body, "")
		if r.status != 200 {
			t.Fatalf("%s: %d %s", s.mode, r.status, r.body)
		}
		content, arguments := read(t, r.body)
		for _, value := range []string{fresh, key} {
			if got := strings.Contains(content, value); got != s.leaks {
				t.Errorf("%s %s: a new value in the text is %v, want %v", s.mode, s.body, got, s.leaks)
			}
		}
		if got := strings.Contains(arguments, freshArgs); got != s.leaks {
			t.Errorf("%s %s: a new value in the call is %v, want %v", s.mode, s.body, got, s.leaks)
		}
		if !s.leaks && !anyToken.MatchString(content) {
			t.Errorf("%s: new values were not replaced with tokens: %s", s.mode, content)
		}
		if !s.leaks {
			var decoded map[string]string
			if err := json.Unmarshal([]byte(arguments), &decoded); err != nil || !anyToken.MatchString(decoded["cc"]) {
				t.Errorf("%s: the value in the call was not replaced: %v", s.mode, err)
			}
		}
	}

	// A value that came with the request is restored, and is not new.
	e.cloud.set("", "")
	r := e.post(t, "balanced", "/chat/completions", chat("chat", "mail "+known), "")
	if content, _ := read(t, r.body); !strings.Contains(content, known) {
		t.Errorf("a value of the request was not restored: %s", r.body)
	}

	events := outputEvents(t, e)
	if len(events) != len(steps)+1 {
		t.Fatalf("%d events", len(events))
	}
	for i := range steps {
		got := events[i].counts
		if got["EMAIL"] != 2 || len(got) != 2 {
			t.Errorf("event %d output_detections = %v", i+1, got)
		}
	}
	if last := events[len(steps)].counts; len(last) != 0 {
		t.Errorf("a value of the request was counted as new output: %v", last)
	}
}

// failing makes the check of an answer fail, for the texts that hold marker.
type failing struct {
	privacy.Service
	marker string
}

func (f failing) Scan(ctx context.Context, texts []string) (privacy.ScanResult, error) {
	for _, text := range texts {
		if strings.Contains(text, f.marker) {
			return privacy.ScanResult{
				Texts: make([][]privacy.Span, len(texts)), Nested: make([][]privacy.Span, len(texts)), Failed: []string{"TEST"},
			}, nil
		}
	}
	return f.Service.Scan(ctx, texts) //nolint:wrapcheck // a stub
}

func TestOutputCheckFails(t *testing.T) {
	e := privacySetup(t, config.NER{})
	const marker = "BOOMBOOM"
	e.wrap = func(s privacy.Service) privacy.Service { return failing{Service: s, marker: marker} }
	e.url = e.serve(nil)
	e.cloud.set(" "+marker, "")

	ask := func(stream string) string {
		return strings.Replace(chat("chat", "halo"), `{`, `{"stream":`+stream+`,`, 1)
	}
	for _, stream := range []string{"false", "true"} {
		// Strict mode refuses the answer, and none of it is sent.
		r := e.post(t, "strict", "/chat/completions", ask(stream), "")
		if r.status != 503 || !strings.Contains(r.body, policy.CodeCheckUnavailable) ||
			strings.Contains(r.body, marker) || strings.Contains(r.body, "halo") {
			t.Errorf("strict stream=%s: %d %s", stream, r.status, r.body)
		}
		// The other modes go on, and say that the check did not finish.
		for _, mode := range []string{"balanced", "monitor"} {
			r := e.post(t, mode, "/chat/completions", ask(stream), "")
			if content, _ := read(t, r.body); r.status != 200 || !strings.Contains(content, marker) {
				t.Errorf("%s stream=%s: %d %s", mode, stream, r.status, r.body)
			}
		}
	}

	var refused, warned int
	for _, ev := range outputEvents(t, e) {
		if ev.code == policy.CodeCheckUnavailable {
			refused++
		}
		if len(ev.warnings) == 1 && ev.warnings[0] == warnOutputCheck {
			warned++
		}
	}
	if refused != 2 || warned != 4 {
		t.Errorf("%d refused and %d warned", refused, warned)
	}
}

func TestOutputOverTheLimit(t *testing.T) {
	e := privacySetup(t, config.NER{})
	const fresh = "baru.orang@contoh.co.id"
	e.cloud.set(" hubungi "+fresh+" sekarang juga", "")
	before := maxOutputBuffer
	maxOutputBuffer = 20
	t.Cleanup(func() { maxOutputBuffer = before })

	body := strings.Replace(chat("chat", "halo"), `{`, `{"stream":true,`, 1)
	// Too large to hold: strict mode refuses it.
	r := e.post(t, "strict", "/chat/completions", body, "")
	if r.status != 503 || !strings.Contains(r.body, policy.CodeCheckUnavailable) || strings.Contains(r.body, "contoh") {
		t.Errorf("strict: %d %s", r.status, r.body)
	}
	// The others send what was held, and go on with the warning.
	for _, mode := range []string{"balanced", "monitor"} {
		r := e.post(t, mode, "/chat/completions", body, "")
		if content, _ := read(t, r.body); r.status != 200 || !strings.Contains(content, fresh) || !strings.HasSuffix(content, "sekarang juga <<EMA") {
			t.Errorf("%s: %d %s", mode, r.status, r.body)
		}
	}

	var refused, warned int
	for _, ev := range outputEvents(t, e) {
		if ev.code == policy.CodeCheckUnavailable {
			refused++
		}
		if len(ev.warnings) == 1 && ev.warnings[0] == warnOutputUnchecked {
			warned++
		}
	}
	if refused != 1 || warned != 2 {
		t.Errorf("%d refused and %d warned", refused, warned)
	}
}
