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
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
	"github.com/egiwibowo13/weir/internal/platform/telemetry"
)

type manualClock struct{ now time.Time }

func (c *manualClock) Now() time.Time { return c.now }

// TestDetectorPacks checks that the chosen packs reach both the chat data plane
// and the standalone privacy API of the wired application.
func TestDetectorPacks(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	var sent string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sent = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"1","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer provider.Close()

	path := filepath.Join(t.TempDir(), "weir.yaml")
	yaml := `
privacy: { detector_packs: [global] }
providers: { cloud: { kind: openai_compatible, base_url: "` + provider.URL + `" } }
models: { big: { provider: cloud, model: v, max_class: confidential } }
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
	now := &manualClock{now: time.Now().UTC()}
	wired := Wire(Deps{DB: database, Crypto: cipher, Clock: now, Logger: discard})
	if err := wired.Settings.Sync(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	// Turning a secret detector off has no effect.
	if _, err := database.Pool.Exec(ctx, `insert into detector_overrides (detector_id, enabled) values ('SECRET_API_KEY', false)`); err != nil {
		t.Fatal(err)
	}

	send := func(h http.Handler, path, key, body string) (int, string) {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+key)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	dataPlane := chi.NewRouter()
	dataPlane.Route("/v1", wired.Gateway.Routes)
	standalone := dataPlaneRouter(discard, telemetry.NewRegistry(), database, database, nil, wired.Privacy)

	admin := chi.NewRouter()
	apps.New(apps.Deps{DB: database, Crypto: cipher, Projects: wired.Settings}).Routes(admin)
	create := func(path, body string) map[string]any {
		code, out := send(admin, path, "", body)
		var made map[string]any
		if err := json.Unmarshal([]byte(out), &made); err != nil || code != 201 {
			t.Fatalf("%s: %d %s", path, code, out)
		}
		return made
	}
	app := create("/applications", `{"name":"App","mode":"balanced"}`)
	key := create("/applications/"+app["id"].(string)+"/keys", `{"name":"k","kind":"test"}`)["key"].(string)

	const email, nik, secret = "rina@contoh.co.id", "3174015708900001", "AKIAIOSFODNN7EXAMPLE"
	text := email + ", NIK " + nik + ", " + secret

	check := func(name string, found, missed []string) {
		t.Helper()
		code, out := send(standalone, "/privacy/v1/scan", key, `{"text":"`+text+`"}`)
		if code != 200 {
			t.Fatalf("%s: scan %d %s", name, code, out)
		}
		for _, id := range found {
			if !strings.Contains(out, `"`+id+`"`) {
				t.Errorf("%s: %s not detected: %s", name, id, out)
			}
		}
		for _, id := range missed {
			if strings.Contains(out, `"`+id+`"`) {
				t.Errorf("%s: %s detected: %s", name, id, out)
			}
		}
		sent = ""
		if code, out := send(dataPlane, "/v1/chat/completions", key, `{"model":"chat","messages":[{"role":"user","content":"`+text+`"}]}`); code != 200 {
			t.Fatalf("%s: chat %d %s", name, code, out)
		}
		values := map[string]string{"EMAIL": email, "ID_NIK": nik, "SECRET_API_KEY": secret}
		for _, id := range found {
			if strings.Contains(sent, values[id]) {
				t.Errorf("%s: the provider got the value of %s", name, id)
			}
		}
		for _, id := range missed {
			if !strings.Contains(sent, values[id]) {
				t.Errorf("%s: the value of %s did not reach the provider", name, id)
			}
		}
	}

	check("weir.yaml", []string{"EMAIL", "SECRET_API_KEY"}, []string{"ID_NIK"})

	// A later choice, as the dashboard stores it, applies without a restart.
	if _, err := database.Pool.Exec(ctx, `update organization set settings = jsonb_set(settings, '{detector_packs}', '["indonesia"]')`); err != nil {
		t.Fatal(err)
	}
	now.now = now.now.Add(time.Minute)
	check("changed", []string{"ID_NIK", "SECRET_API_KEY"}, []string{"EMAIL"})
}
