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
	"time"

	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
	"github.com/egiwibowo13/weir/internal/platform/telemetry"
)

// TestSettingsApplyWithoutRestart changes the detector packs through the admin
// API and expects the next scans to use them, long before the refresh time of
// the detectors passes (a real clock is used).
func TestSettingsApplyWithoutRestart(t *testing.T) {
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
	app := object(http.MethodPost, "/applications", `{"name":"App","mode":"balanced"}`)
	key := object(http.MethodPost, "/applications/"+app["id"].(string)+"/keys", `{"name":"k","kind":"test"}`)["key"].(string)
	standalone := dataPlaneRouter(discard, telemetry.NewRegistry(), database, database, nil, wired.Privacy)

	scan := func() string {
		t.Helper()
		code, out := call(standalone, http.MethodPost, "/privacy/v1/scan", key, `{"text":"rina@contoh.co.id, NIK 3174015708900001"}`)
		if code != 200 {
			t.Fatalf("scan %d %s", code, out)
		}
		return out
	}
	if out := scan(); !strings.Contains(out, `"ID_NIK"`) || !strings.Contains(out, `"EMAIL"`) {
		t.Fatalf("before: %s", out)
	}

	settings := object(http.MethodGet, "/settings", "")
	if settings["name"] != "Acme" || settings["retention_days"] == nil {
		t.Fatalf("settings: %v", settings)
	}
	object(http.MethodPatch, "/settings", `{"detector_packs":["global"]}`)

	deadline := time.Now().Add(3 * time.Second)
	for {
		out := scan()
		if !strings.Contains(out, `"ID_NIK"`) && strings.Contains(out, `"EMAIL"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the change did not apply: %s", out)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
