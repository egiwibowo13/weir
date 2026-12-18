package privacy

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/platform/clock"
)

func standalone(svc Service, logs *strings.Builder) http.Handler {
	r := chi.NewRouter()
	api{svc: svc, logger: slog.New(slog.NewJSONHandler(logs, nil)), secret: func(context.Context) ([]byte, bool) {
		return testSecret, true
	}}.routes(r)
	return r
}

func post(t *testing.T, h http.Handler, path, body, class string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set(classHeader, class)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %d %q", path, rec.Code, rec.Body)
	}
	return rec.Code, out
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestStandaloneScan(t *testing.T) {
	h := standalone(New(Deps{Clock: clock.System{}}).Service(), &strings.Builder{})
	code, out := post(t, h, "/scan", `{"text":"Email saya rina@contoh.co.id"}`, "")
	want := `{"data_class":"confidential","detections":[{"end":28,"score":0.95,"start":11,"type":"EMAIL"}]}`
	if got := asJSON(t, out); code != 200 || got != want {
		t.Errorf("%d %s", code, got)
	}
	code, out = post(t, h, "/scan", `{"messages":[{"role":"system","content":"hi"},{"role":"user","content":"rina@contoh.co.id"}]}`, "restricted")
	want = `{"data_class":"restricted","detections":[{"end":17,"message_index":1,"score":0.95,"start":0,"type":"EMAIL"}]}`
	if got := asJSON(t, out); code != 200 || got != want {
		t.Errorf("%d %s", code, got)
	}
	code, out = post(t, h, "/scan", `{"text":""}`, "")
	if got := asJSON(t, out); code != 200 || got != `{"data_class":"public","detections":[]}` {
		t.Errorf("%d %s", code, got)
	}
}

func TestStandaloneTransformAndRestore(t *testing.T) {
	h := standalone(New(Deps{Clock: clock.System{}}).Service(), &strings.Builder{})
	email := "rina@contoh.co.id"
	token := tokenOf("EMAIL", email, testSecret)

	code, out := post(t, h, "/transform", `{"action":"tokenize","messages":[{"role":"user","content":"a `+email+`"},{"role":"user","content":"`+email+`"}]}`, "")
	if code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	want := asJSON(t, map[string]any{
		"data_class": "confidential",
		"detections": []any{map[string]any{"type": "EMAIL", "count": 2}},
		"mapping":    map[string]string{token: email},
		"messages":   []any{map[string]string{"role": "user", "content": "a " + token}, map[string]string{"role": "user", "content": token}},
	})
	if got := asJSON(t, out); got != want {
		t.Errorf("%s, want %s", got, want)
	}

	code, out = post(t, h, "/transform", `{"action":"mask","text":"https://x.io/a?token=5500005555555559"}`, "")
	want = `{"data_class":"restricted","detections":[{"count":1,"type":"CREDIT_CARD"},{"count":1,"type":"URL_WITH_TOKEN"}],"text":"[URL_WITH_TOKEN]"}`
	if got := asJSON(t, out); code != 200 || got != want {
		t.Errorf("nested: %d %s", code, got)
	}
	code, out = post(t, h, "/transform", `{"action":"mask","text":"a `+email+`"}`, "")
	want = `{"data_class":"confidential","detections":[{"count":1,"type":"EMAIL"}],"text":"a [EMAIL]"}`
	if got := asJSON(t, out); code != 200 || got != want {
		t.Errorf("%d %s", code, got)
	}
	// A tokenize request without anything to hide still returns a mapping.
	code, out = post(t, h, "/transform", `{"action":"tokenize","text":"hi"}`, "")
	if got := asJSON(t, out); code != 200 || got != `{"data_class":"public","detections":[],"mapping":{},"text":"hi"}` {
		t.Errorf("%d %s", code, got)
	}

	code, out = post(t, h, "/restore", asJSON(t, map[string]any{"text": "to " + token + " <<EMAIL_ffffffff>>", "mapping": map[string]string{token: email}}), "")
	want = asJSON(t, map[string]any{"text": "to " + email + " <<EMAIL_ffffffff>>", "unresolved_tokens": []string{"<<EMAIL_ffffffff>>"}})
	if got := asJSON(t, out); code != 200 || got != want {
		t.Errorf("%d %s", code, got)
	}
	code, out = post(t, h, "/restore", `{"text":"x","mapping":{}}`, "")
	if got := asJSON(t, out); code != 200 || got != `{"text":"x","unresolved_tokens":[]}` {
		t.Errorf("%d %s", code, got)
	}
}

func TestStandaloneBadRequests(t *testing.T) {
	logs := &strings.Builder{}
	h := standalone(New(Deps{Clock: clock.System{}}).Service(), logs)
	big := asJSON(t, map[string]any{"text": strings.Repeat("<", 1000), "mapping": map[string]string{"t": strings.Repeat("v", 1<<17)}})
	for _, tt := range []struct {
		path, body, class string
		code              int
	}{
		{"/scan", `rina@x.io`, "", 400},
		{"/scan", `{}`, "", 400},
		{"/scan", `{"text":"a","messages":[{"role":"user","content":"b"}]}`, "", 400},
		{"/scan", `{"messages":[]}`, "", 400},
		{"/scan", `{"messages":[{"role":"user"}]}`, "", 400},
		{"/scan", `{"text":"a","extra":1}`, "", 400},
		{"/scan", `{"text":"a"} {}`, "", 400},
		{"/scan", `{"text":"a"}`, "rina@x.io", 400},
		{"/scan", `{"text":"` + strings.Repeat("a", maxBody) + `"}`, "", 413},
		{"/transform", `{"text":"a"}`, "", 400},
		{"/transform", `{"text":"a","action":"drop"}`, "", 400},
		{"/restore", `{"text":"a"}`, "", 400},
		{"/restore", big, "", 413},
		{"/nothing", `{}`, "", 404},
	} {
		code, out := post(t, h, tt.path, tt.body, tt.class)
		if code != tt.code || strings.Contains(asJSON(t, out), "rina") {
			t.Errorf("%s %.40s: %d %v", tt.path, tt.body, code, out)
		}
	}
}

// broken is a privacy service whose check does not finish.
type broken struct {
	Service
	failed   []string
	classify error
}

func (b broken) Scan(_ context.Context, texts []string) (ScanResult, error) {
	return ScanResult{Texts: make([][]Span, len(texts)), Nested: make([][]Span, len(texts)), Failed: b.failed}, nil
}

func (b broken) Classify(context.Context, ScanResult, DataClass) (Classification, error) {
	return Classification{Class: ClassPublic}, b.classify
}

func TestStandaloneFailsClosed(t *testing.T) {
	for name, svc := range map[string]Service{
		"detector": broken{failed: []string{"PERSON"}},
		"classes":  broken{classify: errors.New("privacy: list detector overrides: down")},
	} {
		logs := &strings.Builder{}
		h := standalone(svc, logs)
		for _, path := range []string{"/scan", "/transform"} {
			body := `{"text":"Rina Wijaya"}`
			if path == "/transform" {
				body = `{"text":"Rina Wijaya","action":"mask"}`
			}
			code, out := post(t, h, path, body, "")
			printed := asJSON(t, out)
			if code != 503 || !strings.Contains(printed, "privacy_check_unavailable") || strings.Contains(printed+logs.String(), "Rina") {
				t.Errorf("%s %s: %d %s", name, path, code, printed)
			}
		}
	}
}
