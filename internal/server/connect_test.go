package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	c := &adminClient{t: t, app: wired}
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
	if field(t, out, "provider_reused") != false || field(t, out, "route", "name") != "support-bot" ||
		field(t, out, "model", "slug") != "gpt-4o" || field(t, out, "model", "max_class") != "internal" {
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

	// A second application reuses provider and model, and gets a route of its own.
	code, second := c.call(http.MethodPost, "/connections",
		`{"application_name":"Support Bot 2","provider_kind":"openai","model":"gpt-4o"}`)
	if code != http.StatusCreated || field(t, second, "provider_reused") != true {
		t.Fatalf("second connect: %d %v", code, second)
	}
	if c.count("/providers") != 1 || c.count("/models") != 1 || c.count("/routes") != 2 {
		t.Fatal("provider and model must be reused")
	}
	if code, _ = c.call(http.MethodPost, "/connections",
		`{"application_name":"Support Bot","provider_kind":"openai","model":"gpt-4o"}`); code != http.StatusConflict {
		t.Fatalf("duplicate name: %d", code)
	}
	if c.count("/applications") != 2 || c.count("/routes") != 2 {
		t.Fatal("a repeated call must not leave anything behind")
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
	if first["slug"] != "openai" || first["has_credentials"] != true {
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
	if len(with) != 1 || with[0] != "Alpha" || field(t, setup, "primary_model", "slug") != "gpt-4o" {
		t.Fatalf("unexpected setup: %v", setup)
	}
	if setup["fallback_model"] != nil || field(t, setup, "provider", "slug") != "openai" {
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
