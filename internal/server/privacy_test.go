package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
	"github.com/egiwibowo13/weir/internal/platform/telemetry"
)

type oneProject uuid.UUID

func (p oneProject) DefaultProjectID(context.Context) (uuid.UUID, error) { return uuid.UUID(p), nil }

// TestPrivacyMode runs the standalone API with a real API key, without the chat
// data plane.
func TestPrivacyMode(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	project := uuid.Must(uuid.NewV7())
	if _, err := database.Pool.Exec(ctx, `insert into projects (id, name) values ($1, 'default')`, project); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	admin := chi.NewRouter()
	apps.New(apps.Deps{DB: database, Crypto: cipher, Projects: oneProject(project)}).Routes(admin)
	create := func(path, body string) map[string]any {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		admin.ServeHTTP(rec, req)
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 201 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return out
	}
	app := create("/applications", `{"name":"App","mode":"monitor"}`)
	key := create("/applications/"+app["id"].(string)+"/keys", `{"name":"k","kind":"test"}`)["key"].(string)

	wired := Wire(Deps{DB: database, Crypto: cipher, Clock: clock.System{}, Logger: discard})
	h := dataPlaneRouter(discard, telemetry.NewRegistry(), database, database, nil, wired.Privacy)
	send := func(path, authorization, body string) (int, string) {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Authorization", authorization)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	body := `{"text":"rina@contoh.co.id","action":"tokenize"}`
	if code, out := send("/privacy/v1/transform", "", body); code != 401 || !strings.Contains(out, "invalid_api_key") {
		t.Errorf("without a key: %d %s", code, out)
	}
	code, out := send("/privacy/v1/transform", "Bearer "+key, body)
	var transformed struct{ Text string }
	err = json.Unmarshal([]byte(out), &transformed)
	if code != 200 || err != nil || !strings.HasPrefix(transformed.Text, "<<EMAIL_") {
		t.Errorf("transform: %d %s", code, out)
	}
	if code, _ := send("/v1/chat/completions", "Bearer "+key, `{}`); code != 404 {
		t.Errorf("chat is served in privacy mode: %d", code)
	}
}

func TestDataPlaneAPIs(t *testing.T) {
	for name, tt := range map[string]struct {
		privacyOnly, standalone bool
		chat, privacyAPI        bool
	}{
		"default":                       {false, false, true, false},
		"standalone switched on":        {false, true, true, true},
		"privacy mode":                  {true, false, false, true},
		"privacy mode, also configured": {true, true, false, true},
	} {
		chat, privacyAPI := dataPlaneAPIs(tt.privacyOnly, tt.standalone, noRoutes, noRoutes)
		if (chat != nil) != tt.chat || (privacyAPI != nil) != tt.privacyAPI {
			t.Errorf("%s: chat %v, privacy %v", name, chat != nil, privacyAPI != nil)
		}
	}
}

// The standalone privacy API has the request limits of the key too.
func TestRateLimitMiddleware(t *testing.T) {
	handler := rateLimit(refuse{})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("request passed") }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/privacy/v1/scan", nil))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "2" || !strings.Contains(rec.Body.String(), "rate_limited") {
		t.Errorf("%d %q %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body)
	}
}

type refuse struct{ usage.Limiter }

func (refuse) AllowRequest(context.Context, apps.Principal) usage.Verdict {
	return usage.Verdict{RetryAfter: 1500 * time.Millisecond}
}
