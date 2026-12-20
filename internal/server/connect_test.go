package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

type adminClient struct {
	t       *testing.T
	app     App
	cookies []*http.Cookie
	csrf    string
	header  http.Header // of the last answer
	raw     string      // body of the last answer
	pool    *pgxpool.Pool
}

// credentials reads the stored credential of a provider.
func (c *adminClient) credentials(id string) []byte {
	c.t.Helper()
	var enc []byte
	if err := c.pool.QueryRow(context.Background(), `select credentials_enc from providers where id = $1`, id).Scan(&enc); err != nil {
		c.t.Fatal(err)
	}
	return enc
}

func (c *adminClient) call(method, target, body string) (int, map[string]any) {
	c.t.Helper()
	req := httptest.NewRequest(method, "/admin/v1"+target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", c.csrf)
	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}
	rec := httptest.NewRecorder()
	c.app.Admin.ServeHTTP(rec, req)
	if ck := rec.Result().Cookies(); len(ck) > 0 {
		c.cookies = ck
	}
	c.header, c.raw = rec.Header(), rec.Body.String()
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			c.t.Fatalf("%s %s: %d %v", method, target, rec.Code, err)
		}
	}
	return rec.Code, out
}

func (c *adminClient) count(target string) int {
	c.t.Helper()
	code, out := c.call(http.MethodGet, target+"?limit=200", "")
	if code != http.StatusOK {
		c.t.Fatalf("%s: %d", target, code)
	}
	return len(out["data"].([]any))
}

func newAdminClient(t *testing.T) *adminClient {
	t.Helper()
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "weir.yaml")
	if err := os.WriteFile(path, []byte("organization: { name: Acme }\n"), 0o600); err != nil {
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
	c := &adminClient{t: t, app: wired, pool: database.Pool}
	code, out := c.call(http.MethodPost, "/auth/login", `{"email":"a@example.com","password":"`+password+`"}`)
	if code != http.StatusOK {
		t.Fatalf("login: %d", code)
	}
	c.csrf = out["csrf_token"].(string)
	return c
}

func field(t *testing.T, m map[string]any, path ...string) any {
	t.Helper()
	var cur any = m
	for _, p := range path {
		next, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("no %v", path)
		}
		cur = next[p]
	}
	return cur
}

func TestConnectionsCreateUsableApplication(t *testing.T) {
	c := newAdminClient(t)
	code, out := c.call(http.MethodPost, "/connections",
		`{"application_name":"Support Bot","provider_kind":"openai","api_key":"sk-test-key","model":"gpt-4o"}`)
	if code != http.StatusCreated {
		t.Fatalf("connect: %d %v", code, out)
	}
	if c.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("the answer holds a key, Cache-Control is %q", c.header.Get("Cache-Control"))
	}
	if _, has := out["provider_reused"]; has || field(t, out, "route", "name") != "support-bot" ||
		field(t, out, "model", "slug") != "support-bot-gpt-4o" || field(t, out, "model", "max_class") != "internal" ||
		field(t, out, "provider", "slug") != "support-bot-openai" {
		t.Fatalf("unexpected connection: %v", out)
	}
	key := field(t, out, "key", "key").(string)
	principal, err := c.app.Apps.Verify(context.Background(), key)
	if err != nil {
		t.Fatalf("key does not verify: %v", err)
	}
	if principal.DefaultRouteID == nil || principal.Application != "Support Bot" {
		t.Fatalf("unexpected principal %+v", principal)
	}
	if strings.Contains(field(t, out, "provider", "slug").(string), "sk-test") || out["provider"].(map[string]any)["has_credentials"] != true {
		t.Fatalf("provider view is wrong: %v", out["provider"])
	}
	if strings.Contains(c.raw, "sk-test-key") {
		t.Fatal("the answer must not carry the provider key")
	}

	// The same key for a second application makes a second provider.
	code, second := c.call(http.MethodPost, "/connections",
		`{"application_name":"Support Bot 2","provider_kind":"openai","api_key":"sk-test-key","model":"gpt-4o"}`)
	if code != http.StatusCreated || field(t, second, "provider", "id") == field(t, out, "provider", "id") {
		t.Fatalf("second connect: %d %v", code, second)
	}
	if c.count("/providers") != 2 || c.count("/models") != 2 || c.count("/routes") != 2 {
		t.Fatal("each application must get its own provider, model and route")
	}
	if code, _ = c.call(http.MethodPost, "/connections",
		`{"application_name":"Support Bot","provider_kind":"openai","api_key":"sk-test-key","model":"gpt-4o"}`); code != http.StatusConflict {
		t.Fatalf("duplicate name: %d", code)
	}
	if c.count("/applications") != 2 || c.count("/routes") != 2 || c.count("/providers") != 2 || c.count("/models") != 2 {
		t.Fatal("a repeated call must not leave anything behind")
	}

	// A new key for the provider of one application changes nothing of the other.
	idA, idB := field(t, out, "provider", "id").(string), field(t, second, "provider", "id").(string)
	before := c.credentials(idB)
	if code, _ = c.call(http.MethodPatch, "/providers/"+idA, `{"api_key":"sk-changed"}`); code != http.StatusOK {
		t.Fatalf("patch provider: %d", code)
	}
	if string(c.credentials(idB)) != string(before) {
		t.Fatal("changing the key of one application changed another")
	}
}

func TestConnectionsReachTheGateway(t *testing.T) {
	c := newAdminClient(t)
	var seen struct {
		mu   sync.Mutex
		auth string
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.mu.Lock()
		seen.auth = r.Header.Get("Authorization")
		seen.mu.Unlock()
		_, _ = io.WriteString(w, `{"id":"r","object":"chat.completion","created":1,"model":"vendor","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"hello"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	}))
	t.Cleanup(upstream.Close)
	code, out := c.call(http.MethodPost, "/connections",
		`{"application_name":"Live App","provider_kind":"openai_compatible","base_url":"`+upstream.URL+`","api_key":"sk-upstream","model":"vendor-model"}`)
	if code != http.StatusCreated {
		t.Fatalf("connect: %d %v", code, out)
	}
	router := chi.NewRouter()
	router.Route("/v1", c.app.Gateway.Routes)
	body := `{"model":"` + field(t, out, "route", "name").(string) + `","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+field(t, out, "key", "key").(string))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "hello") {
		t.Fatalf("gateway: %d %s", rec.Code, rec.Body)
	}
	seen.mu.Lock()
	defer seen.mu.Unlock()
	if seen.auth != "Bearer sk-upstream" {
		t.Fatal("the upstream did not get the key of the application")
	}
}

func TestConnectionsRollBack(t *testing.T) {
	c := newAdminClient(t)
	if code, out := c.call(http.MethodPost, "/connections",
		`{"application_name":"Chat","provider_kind":"openai","api_key":"sk-one","model":"gpt-4o"}`); code != http.StatusCreated {
		t.Fatalf("first: %d %v", code, out)
	}
	tests := []struct {
		name string
		body string
		want int
	}{
		{"application name taken", `{"application_name":"Chat","provider_kind":"anthropic","api_key":"sk-two","model":"claude-x"}`, http.StatusConflict},
		{"application name empty", `{"application_name":"","provider_kind":"anthropic","api_key":"sk-two","model":"claude-x"}`, http.StatusBadRequest},
		{"provider key missing", `{"application_name":"Other","provider_kind":"anthropic","model":"claude-x"}`, http.StatusBadRequest},
		{"no provider", `{"application_name":"Other","model":"claude-x"}`, http.StatusBadRequest},
		{"no model", `{"application_name":"Other","provider_kind":"openai"}`, http.StatusBadRequest},
		{"invalid mode", `{"application_name":"Other","provider_kind":"openai","api_key":"sk-two","model":"gpt-4o","mode":"paranoid"}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code, out := c.call(http.MethodPost, "/connections", tt.body); code != tt.want {
				t.Fatalf("status %d, want %d: %v", code, tt.want, out)
			}
			if c.count("/providers") != 1 || c.count("/models") != 1 || c.count("/routes") != 1 || c.count("/applications") != 1 {
				t.Fatal("a failed call left something behind")
			}
		})
	}
	// The provider that existed before stays intact.
	_, providers := c.call(http.MethodGet, "/providers", "")
	first := providers["data"].([]any)[0].(map[string]any)
	if first["slug"] != "chat-openai" || first["has_credentials"] != true {
		t.Fatalf("existing provider changed: %v", first)
	}
}

func TestOwnRouteAndSetup(t *testing.T) {
	c := newAdminClient(t)
	_, conn := c.call(http.MethodPost, "/connections", `{"application_name":"Alpha","provider_kind":"openai","api_key":"sk-one","model":"gpt-4o"}`)
	shared := field(t, conn, "route", "id").(string)
	_, beta := c.call(http.MethodPost, "/applications",
		`{"name":"Beta","mode":"balanced","default_route_id":"`+shared+`"}`)
	betaID := beta["id"].(string)

	code, setup := c.call(http.MethodGet, "/applications/"+betaID+"/setup", "")
	if code != http.StatusOK {
		t.Fatalf("setup: %d %v", code, setup)
	}
	with := setup["route_shared_with"].([]any)
	if len(with) != 1 || with[0] != "Alpha" || field(t, setup, "primary_model", "slug") != "alpha-gpt-4o" {
		t.Fatalf("unexpected setup: %v", setup)
	}
	if setup["fallback_model"] != nil || field(t, setup, "provider", "slug") != "alpha-openai" {
		t.Fatalf("unexpected setup: %v", setup)
	}
	if _, has := setup["provider"].(map[string]any)["api_key"]; has {
		t.Fatal("setup must not carry credentials")
	}

	code, own := c.call(http.MethodPost, "/applications/"+betaID+"/own-route", "")
	if code != http.StatusOK || own["name"] != "beta" || own["id"] == shared {
		t.Fatalf("own-route: %d %v", code, own)
	}
	_, setup = c.call(http.MethodGet, "/applications/"+betaID+"/setup", "")
	if len(setup["route_shared_with"].([]any)) != 0 || field(t, setup, "route", "id") != own["id"] {
		t.Fatalf("setup after own-route: %v", setup)
	}
	// A route that only this application uses is returned as it is.
	code, again := c.call(http.MethodPost, "/applications/"+betaID+"/own-route", "")
	if code != http.StatusOK || again["id"] != own["id"] || c.count("/routes") != 2 {
		t.Fatalf("second own-route: %d %v", code, again)
	}
	if code, _ = c.call(http.MethodPost, "/applications/not-an-id/own-route", ""); code != http.StatusNotFound {
		t.Fatalf("bad id: %d", code)
	}
}

func TestOwnProviderEndpoint(t *testing.T) {
	c := newAdminClient(t)
	_, conn := c.call(http.MethodPost, "/connections", `{"application_name":"Alpha","provider_kind":"openai","api_key":"sk-one","model":"gpt-4o"}`)
	shared := field(t, conn, "route", "id").(string)
	_, beta := c.call(http.MethodPost, "/applications", `{"name":"Beta","mode":"balanced","default_route_id":"`+shared+`"}`)
	betaID := beta["id"].(string)

	_, setup := c.call(http.MethodGet, "/applications/"+betaID+"/setup", "")
	for _, name := range []string{"route_shared_with", "model_shared_with", "provider_shared_with"} {
		if with := setup[name].([]any); len(with) != 1 || with[0] != "Alpha" {
			t.Fatalf("%s: %v", name, setup)
		}
	}
	code, own := c.call(http.MethodPost, "/applications/"+betaID+"/own-provider", "")
	if code != http.StatusOK || field(t, own, "provider", "slug") != "beta-openai" || field(t, own, "route", "name") != "beta" {
		t.Fatalf("own-provider: %d %v", code, own)
	}
	if strings.Contains(c.raw, "sk-one") || strings.Contains(c.raw, "credentials_enc") {
		t.Fatal("the answer must not carry the credential")
	}
	if own["provider"].(map[string]any)["has_credentials"] != true {
		t.Fatal("the copy keeps a credential")
	}
	if string(c.credentials(field(t, own, "provider", "id").(string))) != string(c.credentials(field(t, conn, "provider", "id").(string))) {
		t.Fatal("the credential is copied as it is")
	}
	_, setup = c.call(http.MethodGet, "/applications/"+betaID+"/setup", "")
	for _, name := range []string{"route_shared_with", "model_shared_with", "provider_shared_with"} {
		if len(setup[name].([]any)) != 0 {
			t.Fatalf("%s must be empty: %v", name, setup)
		}
	}
	if c.count("/providers") != 2 || c.count("/models") != 2 || c.count("/routes") != 2 {
		t.Fatal("the copy adds one provider, one model and one route")
	}
	if code, _ = c.call(http.MethodPost, "/applications/"+betaID+"/own-provider", ""); code != http.StatusOK || c.count("/providers") != 2 {
		t.Fatalf("second own-provider: %d", code)
	}
	if code, _ = c.call(http.MethodPost, "/applications/not-an-id/own-provider", ""); code != http.StatusNotFound {
		t.Fatalf("bad id: %d", code)
	}
}

func TestDeletingAnApplicationRemovesItsChain(t *testing.T) {
	c := newAdminClient(t)
	_, alpha := c.call(http.MethodPost, "/connections", `{"application_name":"Alpha","provider_kind":"openai","api_key":"sk-one","model":"gpt-4o"}`)
	_, gamma := c.call(http.MethodPost, "/connections", `{"application_name":"Gamma","provider_kind":"openai","api_key":"sk-two","model":"gpt-4o"}`)
	_, beta := c.call(http.MethodPost, "/applications",
		`{"name":"Beta","mode":"balanced","default_route_id":"`+field(t, alpha, "route", "id").(string)+`"}`)

	// Beta shares the chain of Alpha, so deleting it removes nothing.
	if code, _ := c.call(http.MethodDelete, "/applications/"+beta["id"].(string), ""); code != http.StatusNoContent {
		t.Fatalf("delete Beta: %d", code)
	}
	if c.count("/providers") != 2 || c.count("/models") != 2 || c.count("/routes") != 2 {
		t.Fatal("a chain that Alpha uses must stay")
	}
	if code, _ := c.call(http.MethodDelete, "/applications/"+field(t, gamma, "application", "id").(string), ""); code != http.StatusNoContent {
		t.Fatalf("delete Gamma: %d", code)
	}
	if c.count("/providers") != 1 || c.count("/models") != 1 || c.count("/routes") != 1 || c.count("/applications") != 1 {
		t.Fatal("the chain of Gamma must go with it")
	}
}
