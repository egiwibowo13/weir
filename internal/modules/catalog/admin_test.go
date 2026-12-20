package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

type fakeTrail struct {
	mu     sync.Mutex
	events []audit.Event
}

func (f *fakeTrail) Write(ev audit.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, ev)
}

type fakeApps struct {
	users    map[uuid.UUID][]string
	released []uuid.UUID
}

func (f *fakeApps) DefaultRouteUsers(context.Context) (map[uuid.UUID][]string, error) {
	return f.users, nil
}

func (f *fakeApps) ReleaseDefaultRoute(_ context.Context, id uuid.UUID) error {
	f.released = append(f.released, id)
	return nil
}

type obj = map[string]any

func TestAdminAPI(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}

	const key, secondKey, fileKey = "sk-sample-first", "sk-sample-second", "sk-sample-file"
	var sentKey string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sentKey = r.Header.Get("Authorization")
		if sentKey != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"bad key ` + sentKey + `"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	t.Cleanup(upstream.Close)

	var logs bytes.Buffer
	trail := &fakeTrail{}
	apps := &fakeApps{users: map[uuid.UUID][]string{}}
	module := New(Deps{DB: database, Crypto: cipher, Audit: trail, Logger: slog.New(slog.NewJSONHandler(&logs, nil))})
	module.UseApplications(apps)
	router := chi.NewRouter()
	module.Routes(router)

	posture := config.Posture{Location: "Cloud", ZeroRetention: "enabled", TrainingUse: "no"}
	err = module.Service().SyncFile(ctx, FileCatalog{
		Providers: map[string]config.Provider{"filed": {
			Kind: "openai_compatible", BaseURL: "https://user:pass@host.test/v1?key=q", APIKey: fileKey, Posture: posture,
		}},
		Models: map[string]config.Model{"filed_model": {Provider: "filed", Model: "m", DisplayName: "Filed", MaxClass: "internal"}},
		Routes: map[string]config.Route{"filed_route": {Primary: "filed_model", TimeoutMS: ptr(1000), MaxRetries: ptr(0)}},
	})
	if err != nil {
		t.Fatal(err)
	}

	var answers strings.Builder
	call := func(method, path string, body any, want int) obj {
		t.Helper()
		var payload bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&payload).Encode(body); err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, path, &payload)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		answers.WriteString(rec.Body.String())
		if rec.Code != want {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		out := obj{}
		if rec.Body.Len() > 0 {
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	errorOf := func(answer obj) (string, obj) {
		t.Helper()
		e, _ := answer["error"].(obj)
		code, _ := e["code"].(string)
		fields, _ := e["fields"].(obj)
		return code, fields
	}
	rows := func(path string) []obj {
		t.Helper()
		var out []obj
		for _, v := range call(http.MethodGet, path, nil, http.StatusOK)["data"].([]any) {
			out = append(out, v.(obj))
		}
		return out
	}
	id := func(o obj) string { return o["id"].(string) }

	filed, filedModel, filedRoute := rows("/providers")[0], rows("/models")[0], rows("/routes")[0]
	if filed["base_url"] != "https://host.test/v1" || filed["has_credentials"] != true || filed["managed_by_file"] != true {
		t.Errorf("file provider: %v", filed)
	}

	// Everything from weir.yaml is read only.
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPatch, "/providers/" + id(filed), obj{"enabled": false}},
		{http.MethodPatch, "/providers/" + id(filed), obj{"posture": obj{"verified": true}}},
		{http.MethodDelete, "/providers/" + id(filed), nil},
		{http.MethodPatch, "/models/" + id(filedModel), obj{"max_class": "restricted"}},
		{http.MethodDelete, "/models/" + id(filedModel), nil},
		{http.MethodPatch, "/routes/" + id(filedRoute), obj{"max_retries": 3}},
		{http.MethodDelete, "/routes/" + id(filedRoute), nil},
	} {
		if code, _ := errorOf(call(c.method, c.path, c.body, http.StatusConflict)); code != "managed_by_file" {
			t.Errorf("%s %s: %s", c.method, c.path, code)
		}
	}

	_, fields := errorOf(call(http.MethodPost, "/providers",
		obj{"slug": "Bad Slug", "kind": "openai", "base_url": "https://u:p@host.test", "posture": obj{"source_url": "javascript:x"}},
		http.StatusBadRequest))
	for _, field := range []string{"slug", "base_url", "api_key", "source_url"} {
		if fields[field] == nil {
			t.Errorf("no error for %s: %v", field, fields)
		}
	}

	provider := call(http.MethodPost, "/providers", obj{
		"slug": "mine", "kind": "openai_compatible", "base_url": upstream.URL, "api_key": key,
		"posture": obj{"location": "Cloud, US", "zero_retention": "enabled", "verified": true},
	}, http.StatusCreated)
	if provider["has_credentials"] != true || provider["posture"].(obj)["verified_at"] == nil {
		t.Errorf("new provider: %v", provider)
	}
	var stored []byte
	if err := database.Pool.QueryRow(ctx, `select credentials_enc from providers where slug = 'mine'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if plain, err := cipher.Decrypt(stored); err != nil || string(plain) != key || bytes.Contains(stored, []byte(key)) {
		t.Error("credential is not stored encrypted")
	}
	if code, _ := errorOf(call(http.MethodPost, "/providers",
		obj{"slug": "mine", "kind": "openai", "api_key": key}, http.StatusConflict)); code != "name_taken" {
		t.Errorf("duplicate: %s", code)
	}

	// The same kind and address cannot be added twice, whatever the case or the closing slash.
	_, taken := errorOf(call(http.MethodPost, "/providers",
		obj{"slug": "again", "kind": "openai_compatible", "base_url": strings.ToUpper(upstream.URL) + "/", "api_key": key},
		http.StatusBadRequest))
	if taken["base_url"] == nil {
		t.Errorf("no error for a taken address: %v", taken)
	}

	testPath := "/providers/" + id(provider) + "/test"
	if got := call(http.MethodPost, testPath, nil, http.StatusOK); got["ok"] != true || got["latency_ms"] == nil {
		t.Errorf("test: %v", got)
	}

	// The stored key does not follow an address change.
	sentKey = ""
	_, fields = errorOf(call(http.MethodPatch, "/providers/"+id(provider), obj{"base_url": "http://other.test"}, http.StatusBadRequest))
	if fields["api_key"] == nil {
		t.Errorf("address change kept the key: %v", fields)
	}
	call(http.MethodPatch, "/providers/"+id(provider), obj{"api_key": secondKey}, http.StatusOK)
	if got := call(http.MethodPost, testPath, nil, http.StatusOK); got["ok"] != false || got["error"] != "The provider rejected the key" {
		t.Errorf("test with a wrong key: %v", got)
	}
	changed := call(http.MethodPatch, "/providers/"+id(provider), obj{"posture": obj{"zero_retention": "not_set"}}, http.StatusOK)
	if changed["posture"].(obj)["verified_at"] != nil || changed["posture"].(obj)["location"] != "Cloud, US" {
		t.Errorf("posture: %v", changed["posture"])
	}
	removed := call(http.MethodPatch, "/providers/"+id(provider), obj{"api_key": ""}, http.StatusOK)
	if removed["has_credentials"] != false {
		t.Errorf("key not removed: %v", removed)
	}
	if _, fields = errorOf(call(http.MethodPatch, "/providers/"+id(provider), obj{"base_url": nil}, http.StatusBadRequest)); fields["base_url"] == nil {
		t.Errorf("address removed: %v", fields)
	}

	newModel := func(slug string) obj {
		return obj{"slug": slug, "provider_id": id(provider), "provider_model": "llama", "display_name": "Llama",
			"max_class": "restricted", "price_in_per_mtok": "1.50"}
	}
	model := call(http.MethodPost, "/models", newModel("one"), http.StatusCreated)
	other := call(http.MethodPost, "/models", newModel("two"), http.StatusCreated)
	if model["price_in_per_mtok"] != "1.5" || model["price_out_per_mtok"] != nil {
		t.Errorf("prices: %v", model)
	}
	bad := newModel("three")
	bad["price_in_per_mtok"], bad["max_class"] = "1e9999999", "secret"
	if _, fields = errorOf(call(http.MethodPost, "/models", bad, http.StatusBadRequest)); fields["price_in_per_mtok"] == nil || fields["max_class"] == nil {
		t.Errorf("model fields: %v", fields)
	}
	cleared := call(http.MethodPatch, "/models/"+id(model), obj{"price_in_per_mtok": nil, "enabled": false}, http.StatusOK)
	if cleared["price_in_per_mtok"] != nil || cleared["enabled"] != false || cleared["display_name"] != "Llama" {
		t.Errorf("patched model: %v", cleared)
	}

	if _, fields = errorOf(call(http.MethodPost, "/routes",
		obj{"name": "chat", "primary_model_id": uuid.NewString(), "timeout_ms": 0, "max_retries": 11}, http.StatusBadRequest)); len(fields) != 3 {
		t.Errorf("route fields: %v", fields)
	}
	route := call(http.MethodPost, "/routes",
		obj{"name": "chat", "primary_model_id": id(model), "fallback_model_id": id(other)}, http.StatusCreated)
	if route["timeout_ms"] != 30000.0 || route["max_retries"] != 2.0 {
		t.Errorf("route defaults: %v", route)
	}
	// A route and a model never share a name, in either order.
	if code, _ := errorOf(call(http.MethodPost, "/routes",
		obj{"name": "two", "primary_model_id": id(model)}, http.StatusConflict)); code != "name_taken" {
		t.Errorf("route named like a model: %s", code)
	}
	for _, slug := range []string{"chat", "filed_route"} {
		if code, _ := errorOf(call(http.MethodPost, "/models", newModel(slug), http.StatusConflict)); code != "name_taken" {
			t.Errorf("model named like route %s: %s", slug, code)
		}
	}
	apps.users[uuid.MustParse(id(route))] = []string{"Support Copilot"}
	patched := call(http.MethodPatch, "/routes/"+id(route), obj{"fallback_model_id": nil, "timeout_ms": 60000}, http.StatusOK)
	if patched["fallback_model_id"] != nil || patched["timeout_ms"] != 60000.0 || fmt.Sprint(patched["used_by"]) != "[Support Copilot]" {
		t.Errorf("patched route: %v", patched)
	}

	// Rows that others refer to stay.
	for _, path := range []string{"/providers/" + id(provider), "/models/" + id(model), "/routes/" + id(route)} {
		if code, _ := errorOf(call(http.MethodDelete, path, nil, http.StatusConflict)); code != "in_use" {
			t.Errorf("delete %s: %s", path, code)
		}
	}
	delete(apps.users, uuid.MustParse(id(route)))
	call(http.MethodDelete, "/routes/"+id(route), nil, http.StatusNoContent)
	if len(apps.released) != 1 {
		t.Errorf("released %v", apps.released)
	}
	call(http.MethodDelete, "/models/"+id(model), nil, http.StatusNoContent)
	call(http.MethodDelete, "/models/"+id(other), nil, http.StatusNoContent)
	call(http.MethodDelete, "/providers/"+id(provider), nil, http.StatusNoContent)
	call(http.MethodDelete, "/providers/"+id(provider), nil, http.StatusNotFound)
	call(http.MethodPatch, "/routes/not-an-id", obj{}, http.StatusNotFound)

	first := call(http.MethodPost, "/providers", obj{"slug": "extra", "kind": "ollama", "base_url": upstream.URL}, http.StatusCreated)
	page := call(http.MethodGet, "/providers?limit=1", nil, http.StatusOK)
	cursor, _ := page["next_cursor"].(string)
	if next := rows("/providers?limit=1&cursor=" + cursor); len(next) != 1 || next[0]["id"] != first["id"] {
		t.Errorf("second page: %v", next)
	}

	events, err := json.Marshal(trail.events)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{key, secondKey, fileKey} {
		for name, text := range map[string]string{"answers": answers.String(), "audit": string(events), "logs": logs.String()} {
			if strings.Contains(text, secret) {
				t.Errorf("%s hold a credential", name)
			}
		}
	}
	if len(trail.events) == 0 || trail.events[0].Action != "provider_created" {
		t.Errorf("audit events: %d", len(trail.events))
	}
}
