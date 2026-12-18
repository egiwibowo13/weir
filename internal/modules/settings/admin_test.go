package settings

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/settings/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

type recorder struct {
	mu     sync.Mutex
	events []audit.Event
}

func (r *recorder) Write(ev audit.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
}

// call returns the status and the body, with the error of a failure unwrapped.
func call(t *testing.T, h http.Handler, method, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, "/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if inner, ok := out["error"].(map[string]any); ok {
		out = inner
	}
	return rec.Code, out
}

func TestSettingsAPI(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	events := &recorder{}
	module := New(Deps{DB: database, Audit: events, Catalog: &fakeCatalog{}, Policy: &fakePolicy{}})
	changed := make(chan struct{}, 4)
	module.OnChange(func(context.Context) { changed <- struct{}{} })
	cfg := load(t, "organization: { name: Acme }\nprivacy: { default_mode: strict }\n")
	if err := module.Service().Sync(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	module.Routes(r)

	code, got := call(t, r, http.MethodGet, "")
	managed, _ := got["managed_by_file"].([]any)
	if code != http.StatusOK || got["name"] != "Acme" || got["default_mode"] != "strict" || len(managed) != 2 {
		t.Fatalf("get: %d %v", code, got)
	}

	// Changes of fields that weir.yaml sets are refused, and nothing is saved.
	for _, body := range []string{`{"name":"Other"}`, `{"default_mode":"monitor","retention_days":5}`} {
		code, got = call(t, r, http.MethodPatch, body)
		if code != http.StatusConflict || got["code"] != "managed_by_file" {
			t.Errorf("%s: %d %v", body, code, got)
		}
	}

	// Validation names the field and never echoes the value.
	for body, field := range map[string]string{
		`{"timezone":"Mars/Base"}`:            "timezone",
		`{"timezone":""}`:                     "timezone",
		`{"detector_packs":["klingon"]}`:      "detector_packs",
		`{"retention_days":-1}`:               "retention_days",
		`{"retention_days":1,"timezone":"x"}`: "timezone",
	} {
		code, got = call(t, r, http.MethodPatch, body)
		fields, _ := got["fields"].(map[string]any)
		if code != http.StatusBadRequest || fields[field] == nil {
			t.Errorf("%s: %d %v", body, code, got)
		}
	}
	if code, _ = call(t, r, http.MethodPatch, `{"unknown":1}`); code != http.StatusBadRequest {
		t.Errorf("unknown field: %d", code)
	}

	code, got = call(t, r, http.MethodPatch, `{"timezone":"Asia/Jakarta","detector_packs":["secrets","global"],"ner_enabled":false,"retention_days":30}`)
	if code != http.StatusOK || got["timezone"] != "Asia/Jakarta" || got["retention_days"] != float64(30) || got["ner_enabled"] != false {
		t.Fatalf("patch: %d %v", code, got)
	}
	if packs, _ := json.Marshal(got["detector_packs"]); string(packs) != `["global","secrets"]` {
		t.Errorf("packs %s", packs)
	}
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("the change was not announced")
	}

	// The services read the new values at once.
	svc := module.Service()
	if days, err := svc.RetentionDays(ctx); err != nil || days != 30 {
		t.Errorf("retention %d %v", days, err)
	}
	if on, err := svc.NEREnabled(ctx); err != nil || on {
		t.Errorf("ner %v %v", on, err)
	}
	if packs, err := svc.DetectorPacks(ctx); err != nil || !slices.Equal(packs, []string{"global", "secrets"}) {
		t.Errorf("packs %v %v", packs, err)
	}

	// The audit event holds keys only.
	events.mu.Lock()
	defer events.mu.Unlock()
	if len(events.events) != 1 {
		t.Fatalf("%d events", len(events.events))
	}
	details, _ := json.Marshal(events.events[0].Details)
	if string(details) != `{"keys":["timezone","detector_packs","ner_enabled","retention_days"]}` {
		t.Errorf("details %s", details)
	}
}

// Without managed fields the default mode moves the default project too.
func TestPatchDefaultMode(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	module := New(Deps{DB: database, Catalog: &fakeCatalog{}, Policy: &fakePolicy{}})
	if err := module.Service().Sync(ctx, load(t, "organization: { name: Acme }\n")); err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	module.Routes(r)
	if code, got := call(t, r, http.MethodPatch, `{"default_mode":"monitor"}`); code != http.StatusOK || got["default_mode"] != "monitor" {
		t.Fatalf("%d %v", code, got)
	}
	projects, err := dbgen.New(database.Pool).ListProjects(ctx)
	if err != nil || len(projects) != 1 || projects[0].DefaultMode != dbgen.PrivacyModeMonitor {
		t.Errorf("%+v %v", projects, err)
	}
}
