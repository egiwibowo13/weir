package identity

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

const password = "a-long-sample-password"

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type recorder struct{ actions []string }

func (r *recorder) Write(ev audit.Event) { r.actions = append(r.actions, ev.Action) }

type request struct {
	method, path, body, cookie, csrf, contentType string
}

func router(m *Module) http.Handler {
	r := chi.NewRouter()
	m.PublicRoutes(r)
	r.Group(func(r chi.Router) {
		r.Use(m.Service().RequireAdmin)
		m.Routes(r)
	})
	return r
}

func do(h http.Handler, q request) *httptest.ResponseRecorder {
	req := httptest.NewRequest(q.method, q.path, strings.NewReader(q.body))
	if q.method == http.MethodPost {
		contentType := q.contentType
		if contentType == "" {
			contentType = "application/json"
		}
		req.Header.Set("Content-Type", contentType)
	}
	if q.cookie != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: q.cookie})
	}
	if q.csrf != "" {
		req.Header.Set(csrfHeader, q.csrf)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, status int, want string) {
	t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String(), want) {
		t.Errorf("got %d %s, want %d %q", rec.Code, strings.TrimSpace(rec.Body.String()), status, want)
	}
}

func signedIn(t *testing.T, rec *httptest.ResponseRecorder) (cookie *http.Cookie, csrf string) {
	t.Helper()
	var body sessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.CSRFToken == "" {
		t.Fatalf("no session: %d %s", rec.Code, rec.Body)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies: %v", cookies)
	}
	return cookies[0], body.CSRFToken
}

func login(h http.Handler, email, pass string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"email": email, "password": pass})
	return do(h, request{method: "POST", path: "/auth/login", body: string(body)})
}

func setupBody(token, email, pass string) string {
	body, _ := json.Marshal(map[string]string{"setup_token": token, "email": email, "name": "Admin", "password": pass})
	return string(body)
}

func TestSetupAndSessions(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	clk := &fakeClock{now: time.Now().UTC()}
	audited := &recorder{}
	var logs strings.Builder
	m := New(Deps{DB: database, Clock: clk, Audit: audited, Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	h := router(m)
	setup := func(token, email, pass string) *httptest.ResponseRecorder {
		return do(h, request{method: "POST", path: "/setup", body: setupBody(token, email, pass)})
	}

	expect(t, do(h, request{method: "GET", path: "/setup/status"}), 200, `{"needs_setup":true}`)
	expect(t, setup("", "a@example.com", password), 403, "invalid_setup_token")
	token, needed, err := m.Service().StartSetup(ctx)
	if err != nil || !needed || len(token) != tokenChars {
		t.Fatalf("setup token: %v %v", needed, err)
	}
	expect(t, setup("wrong", "a@example.com", password), 403, "invalid_setup_token")
	expect(t, setup(token, "nope", "short"), 400, `"password":"Use 12 to 128 characters"`)
	expect(t, do(h, request{method: "POST", path: "/setup", body: setupBody(token, "a@example.com", password), contentType: "text/plain"}), 415, "unsupported_media_type")
	expect(t, do(h, request{method: "POST", path: "/setup", body: `{"nope":1}`}), 400, "invalid_body")

	rec := setup(token, "a@example.com", password)
	expect(t, rec, 201, `"is_owner":true`)
	cookie, csrf := signedIn(t, rec)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Secure || cookie.Name != "weir_session" {
		t.Errorf("cookie: %+v", cookie)
	}
	expect(t, setup(token, "b@example.com", password), 409, "setup_done")
	expect(t, do(h, request{method: "GET", path: "/setup/status"}), 200, `{"needs_setup":false}`)
	if _, needed, _ := m.Service().StartSetup(ctx); needed {
		t.Error("setup offered twice")
	}

	expect(t, do(h, request{method: "GET", path: "/auth/me"}), 401, "unauthorized")
	expect(t, do(h, request{method: "GET", path: "/auth/me", cookie: "forged"}), 401, "unauthorized")
	expect(t, do(h, request{method: "GET", path: "/auth/me", cookie: cookie.Value}), 200, `"email":"a@example.com"`)
	expect(t, do(h, request{method: "POST", path: "/auth/logout", cookie: cookie.Value}), 403, "invalid_csrf_token")
	expect(t, do(h, request{method: "POST", path: "/auth/logout", cookie: cookie.Value, csrf: "wrong"}), 403, "invalid_csrf_token")
	expect(t, do(h, request{method: "POST", path: "/auth/logout", cookie: cookie.Value, csrf: csrf}), 204, "")
	expect(t, do(h, request{method: "GET", path: "/auth/me", cookie: cookie.Value}), 401, "unauthorized")

	// Email is not case sensitive. Sessions expire.
	cookie, _ = signedIn(t, login(h, "A@Example.com", password))
	clk.advance(sessionTTL - time.Minute)
	expect(t, do(h, request{method: "GET", path: "/auth/me", cookie: cookie.Value}), 200, "a@example.com")
	clk.advance(2 * time.Minute)
	expect(t, do(h, request{method: "GET", path: "/auth/me", cookie: cookie.Value}), 401, "unauthorized")

	// A password reset signs out everywhere.
	cookie, _ = signedIn(t, login(h, "a@example.com", password))
	if err := m.Service().ResetPassword(ctx, "a@example.com", password+"-new"); err != nil {
		t.Fatal(err)
	}
	expect(t, do(h, request{method: "GET", path: "/auth/me", cookie: cookie.Value}), 401, "unauthorized")
	expect(t, login(h, "a@example.com", password), 401, "invalid_credentials")
	expect(t, login(h, "a@example.com", password+"-new"), 200, "csrf_token")

	// Lock after 5 failures, for known and unknown emails alike.
	for _, email := range []string{"a@example.com", "ghost@example.com"} {
		for range maxFailures {
			expect(t, login(h, email, "wrong password!"), 401, "invalid_credentials")
		}
		rec := login(h, email, password+"-new")
		expect(t, rec, 429, "login_locked")
		if got := rec.Header().Get("Retry-After"); got != "900" {
			t.Errorf("Retry-After = %q", got)
		}
	}
	clk.advance(lockDuration + time.Second)
	expect(t, login(h, "a@example.com", password+"-new"), 200, "csrf_token")

	want := "setup,logout,login,login,password_reset,login,login"
	if got := strings.Join(audited.actions, ","); got != want {
		t.Errorf("audit = %s, want %s", got, want)
	}

	// Database errors are logged, and the client only sees a generic message.
	database.Close()
	expect(t, do(h, request{method: "GET", path: "/setup/status"}), 500, "internal_error")
	if !strings.Contains(logs.String(), "admin request failed") || strings.Contains(logs.String(), password) {
		t.Errorf("logs: %s", logs.String())
	}
}

func TestLockIsSharedThroughRedis(t *testing.T) {
	ctx := context.Background()
	container, err := redis.Run(ctx, "redis:7-alpine")
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	url, err := container.ConnectionString(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client, err := cache.Open(url, prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	clk := &fakeClock{now: time.Now()}
	first, second := newThrottle(client, clk), newThrottle(client, clk)
	for i := range maxFailures {
		instance := []*throttle{first, second}[i%2]
		if _, locked := instance.attempt(ctx, "A@example.com"); locked {
			t.Fatalf("locked at attempt %d", i+1)
		}
	}
	retryAfter, locked := second.attempt(ctx, "a@example.com")
	if !locked || retryAfter < lockDuration-time.Minute || retryAfter > lockDuration {
		t.Errorf("locked %v, retry after %v", locked, retryAfter)
	}
	keys, err := client.Redis().Keys(ctx, "*").Result()
	if err != nil || len(keys) != 1 || strings.Contains(keys[0], "example.com") {
		t.Errorf("keys %v, err %v", keys, err)
	}
	first.reset(ctx, "a@example.com")
	if _, locked := newThrottle(client, clk).attempt(ctx, "a@example.com"); locked {
		t.Error("reset did not clear the shared count")
	}
}
