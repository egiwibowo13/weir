package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"encoding/base64"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

// TestActivityOfRealRequests sends a request with sensitive values through the
// wired application and reads it back as Activity does.
func TestActivityOfRealRequests(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"1","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"reply-marker"},"finish_reason":"stop"}]}`)
	}))
	defer provider.Close()

	path := filepath.Join(t.TempDir(), "weir.yaml")
	yaml := `
providers: { cloud: { kind: openai_compatible, base_url: "` + provider.URL + `" } }
models: { big: { provider: cloud, model: v, display_name: "Big Model", max_class: restricted } }
routes: { chat: { primary: big } }
`
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"WEIR_CONFIG":       path,
		"WEIR_DATABASE_URL": "postgres://db/weir",
		"WEIR_REDIS_URL":    "redis://redis:6379",
		"WEIR_MASTER_KEY":   base64.StdEncoding.EncodeToString(make([]byte, 32)),
	}
	cfg, err := config.Load(func(name string) (string, bool) { v, ok := env[name]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	wired := Wire(Deps{DB: database, Crypto: cipher, Clock: clock.System{}, Logger: discard})
	if err := wired.Settings.Sync(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	const password = "a long test password"
	if _, err := wired.Identity.CreateAdmin(ctx, identity.NewAdmin{Email: "a@example.com", Name: "Ana", Password: password}); err != nil {
		t.Fatal(err)
	}

	var cookies []*http.Cookie
	var csrf string
	call := func(h http.Handler, method, target, key, body string) (int, string) {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", csrf)
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if c := rec.Result().Cookies(); len(c) > 0 {
			cookies = c
		}
		return rec.Code, rec.Body.String()
	}
	object := func(method, target, body string) map[string]any {
		t.Helper()
		code, out := call(wired.Admin, method, "/admin/v1"+target, "", body)
		var made map[string]any
		if err := json.Unmarshal([]byte(out), &made); err != nil || code >= 300 {
			t.Fatalf("%s: %d %s", target, code, out)
		}
		return made
	}
	csrf = object(http.MethodPost, "/auth/login", `{"email":"a@example.com","password":"`+password+`"}`)["csrf_token"].(string)
	app := object(http.MethodPost, "/applications", `{"name":"=Claims","mode":"balanced"}`)
	key := object(http.MethodPost, "/applications/"+app["id"].(string)+"/keys", `{"name":"Claims prod","kind":"test"}`)["key"].(string)

	const email, nik = "rina@contoh.co.id", "3174015708900001"
	dataPlane := chi.NewRouter()
	dataPlane.Route("/v1", wired.Gateway.Routes)
	if code, out := call(dataPlane, http.MethodPost, "/v1/chat/completions", key,
		`{"model":"chat","messages":[{"role":"user","content":"prompt-marker `+email+` NIK `+nik+`"}]}`); code != 200 {
		t.Fatalf("chat: %d %s", code, out)
	}
	stopped, cancel := context.WithTimeout(ctx, time.Second)
	wired.Audit(stopped) // writes what is queued, then returns
	cancel()

	list := object(http.MethodGet, "/events?application_id="+app["id"].(string), "")
	events := list["data"].([]any)
	if len(events) != 1 {
		t.Fatalf("events: %v", list)
	}
	ev := events[0].(map[string]any)
	if ev["application"] != "=Claims" || ev["model"] != "Big Model" {
		t.Errorf("names: %v", ev)
	}
	detail := object(http.MethodGet, "/events/"+ev["id"].(string), "")
	if detail["api_key"] != "Claims prod, ••••"+key[len(key)-4:] || detail["provider"] != "cloud" {
		t.Errorf("detail names: %v", detail)
	}
	admins := object(http.MethodGet, "/events", "")["data"].([]any)
	if last := admins[len(admins)-1].(map[string]any); last["admin"] != "Ana" {
		t.Errorf("admin name: %v", last)
	}

	_, export := call(wired.Admin, http.MethodGet, "/admin/v1/events/export.csv", "", "")
	if !strings.Contains(export, "'=Claims") {
		t.Errorf("formula not neutralized: %s", export)
	}
	// The route moves to another model and the old model and its provider are
	// switched off. History keeps their names.
	for _, statement := range []string{
		`insert into providers (id, slug, kind) values (gen_random_uuid(), 'other', 'ollama')`,
		`insert into models (id, slug, provider_id, provider_model, display_name)
		 select gen_random_uuid(), 'new', id, 'n', 'New Model' from providers where slug = 'other'`,
		`update routes set primary_model_id = (select id from models where slug = 'new') where name = 'chat'`,
		`update models set enabled = false where slug = 'big'`,
		`update providers set enabled = false where slug = 'cloud'`,
	} {
		if _, err := database.Pool.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	later := object(http.MethodGet, "/events/"+ev["id"].(string), "")
	if later["model"] != "Big Model" || later["provider"] != "cloud" {
		t.Errorf("names after the route moved: %v", later)
	}

	everything, err := json.Marshal([]any{list, detail, admins, export})
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{email, nik, "prompt-marker", "reply-marker", key, password} {
		if strings.Contains(string(everything), secret) {
			t.Errorf("the trail shows %q", secret)
		}
	}
}
