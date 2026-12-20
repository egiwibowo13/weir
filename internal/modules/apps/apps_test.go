package apps

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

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

type fixedProject uuid.UUID

func (p fixedProject) DefaultProjectID(context.Context) (uuid.UUID, error) { return uuid.UUID(p), nil }

type env struct {
	db      *db.DB
	clock   *fakeClock
	audit   *recorder
	module  *Module
	handler http.Handler
	deps    Deps
}

func setup(t *testing.T) *env {
	t.Helper()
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
	e := &env{db: database, clock: &fakeClock{now: time.Now().UTC().Truncate(time.Second)}, audit: &recorder{}}
	e.deps = Deps{DB: database, Crypto: cipher, Clock: e.clock, Audit: e.audit, Projects: fixedProject(project)}
	e.module = New(e.deps)
	r := chi.NewRouter()
	e.module.Routes(r)
	e.handler = r
	return e
}

// call sends an admin request and decodes the response into out.
func (e *env) call(t *testing.T, method, path, body string, status int, out any) string {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	if rec.Code != status {
		t.Fatalf("%s %s: got %d %s, want %d", method, path, rec.Code, rec.Body, status)
	}
	raw := rec.Body.String()
	if out != nil {
		if err := json.Unmarshal([]byte(raw), out); err != nil {
			t.Fatal(err)
		}
	}
	return raw
}

// dataPlane sends a request with an Authorization header through Authenticate.
func dataPlane(m *Module, authorization string) (int, string) {
	h := m.Service().Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := PrincipalFrom(r.Context())
		_, _ = io.WriteString(w, p.Application+" "+p.Mode)
	}))
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func (e *env) newApp(t *testing.T, name string) Application {
	t.Helper()
	var app Application
	e.call(t, "POST", "/applications", `{"name":"`+name+`","mode":"balanced","rpm_limit":600,"tags":{"team":"support"}}`, 201, &app)
	return app
}

func (e *env) newKey(t *testing.T, app Application, body string) createdKey {
	t.Helper()
	var key createdKey
	e.call(t, "POST", "/applications/"+app.ID.String()+"/keys", body, 201, &key)
	return key
}

func TestApplications(t *testing.T) {
	e := setup(t)
	first := e.newApp(t, "Support")
	second := e.newApp(t, "Claims")
	if first.Mode != "balanced" || *first.RPMLimit != 600 || first.TPMLimit != nil || first.Tags["team"] != "support" {
		t.Errorf("created %+v", first)
	}
	e.call(t, "POST", "/applications", `{"name":"Support","mode":"strict"}`, 409, nil)
	got := e.call(t, "POST", "/applications", `{"name":" ","mode":"loose","rpm_limit":0,"tpm_limit":-1,"tags":{"":"x"}}`, 400, nil)
	for _, field := range []string{`"name"`, `"mode"`, `"rpm_limit"`, `"tpm_limit"`, `"tags"`} {
		if !strings.Contains(got, field) {
			t.Errorf("missing %s in %s", field, got)
		}
	}
	e.call(t, "POST", "/applications", `{"name":"X","mode":"strict","default_route_id":"`+uuid.NewString()+`"}`, 400, nil)

	// The tokenization secret is stored encrypted and differs per application.
	var secrets int
	if err := e.db.Pool.QueryRow(context.Background(),
		`select count(distinct token_secret_enc) from applications where length(token_secret_enc) > 32`).Scan(&secrets); err != nil || secrets != 2 {
		t.Errorf("secrets = %d, err %v", secrets, err)
	}

	var page struct {
		Data       []Application `json:"data"`
		NextCursor *string       `json:"next_cursor"`
	}
	e.call(t, "GET", "/applications?limit=1", "", 200, &page)
	if len(page.Data) != 1 || page.Data[0].ID != first.ID || page.NextCursor == nil {
		t.Fatalf("page 1: %+v", page)
	}
	e.call(t, "GET", "/applications?limit=1&cursor="+*page.NextCursor, "", 200, &page)
	if len(page.Data) != 1 || page.Data[0].ID != second.ID || page.NextCursor != nil {
		t.Fatalf("page 2: %+v", page)
	}
	e.call(t, "GET", "/applications?limit=0", "", 400, nil)
	e.call(t, "GET", "/applications?cursor=!!", "", 400, nil)

	path := "/applications/" + first.ID.String()
	var updated Application
	e.call(t, "PATCH", path, `{"mode":"strict","rpm_limit":null}`, 200, &updated)
	if updated.Mode != "strict" || updated.RPMLimit != nil || updated.Name != "Support" || updated.Tags["team"] != "support" {
		t.Errorf("patched %+v", updated)
	}
	e.call(t, "PATCH", path, `{"name":null}`, 400, nil)
	e.call(t, "PATCH", path, `{"name":"Claims"}`, 409, nil)
	e.call(t, "PATCH", "/applications/"+uuid.NewString(), `{}`, 404, nil)
	e.call(t, "GET", "/applications/nope", "", 404, nil)

	key := e.newKey(t, first, `{"name":"Production","kind":"live"}`)
	e.call(t, "DELETE", path, "", 204, nil)
	e.call(t, "DELETE", path, "", 404, nil)
	e.call(t, "GET", path, "", 404, nil)
	e.call(t, "POST", path+"/keys", `{"name":"x","kind":"live"}`, 404, nil)
	e.call(t, "GET", path+"/keys", "", 404, nil)
	if code, _ := dataPlane(e.module, "Bearer "+key.Key); code != 401 {
		t.Errorf("key of a deleted application: %d", code)
	}

	// The name of a deleted application is free again, also for a rename.
	reused := e.newApp(t, "Support")
	if reused.ID == first.ID || reused.KeyCount != 0 {
		t.Errorf("reused %+v", reused)
	}
	e.call(t, "DELETE", "/applications/"+reused.ID.String(), "", 204, nil)
	e.call(t, "PATCH", "/applications/"+second.ID.String(), `{"name":"Support"}`, 200, nil)
}

func TestKeys(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	app := e.newApp(t, "Support")
	keysPath := "/applications/" + app.ID.String() + "/keys"

	e.call(t, "POST", keysPath, `{"name":"","kind":"prod","expires_at":"2000-01-01T00:00:00Z"}`, 400, nil)
	live := e.newKey(t, app, `{"name":"Production","kind":"live"}`)
	expiry := e.clock.Now().Add(time.Hour).Format(time.RFC3339)
	test := e.newKey(t, app, `{"name":"Staging","kind":"test","expires_at":"`+expiry+`"}`)
	if !keyFormat.MatchString(live.Key) || !strings.HasPrefix(test.Key, "wr_test_") ||
		live.Prefix != live.Key[:12] || live.Last4 != live.Key[len(live.Key)-4:] {
		t.Fatalf("bad key shape: %s %s", live.Prefix, live.Last4)
	}

	// The key is shown once: not in lists, and only its hash is stored.
	list := e.call(t, "GET", keysPath, "", 200, nil)
	if strings.Contains(list, live.Key) || strings.Contains(list, `"key":`) || !strings.Contains(list, live.Prefix) {
		t.Errorf("list leaks the key or misses it: %s", list)
	}
	var leaked bool
	if err := e.db.Pool.QueryRow(ctx, `select exists (select 1 from api_keys k where k::text like '%' || $1 || '%')`,
		live.Key[12:]).Scan(&leaked); err != nil || leaked {
		t.Errorf("key stored in clear text: %v %v", leaked, err)
	}

	if code, body := dataPlane(e.module, "Bearer "+live.Key); code != 200 || body != "Support balanced" {
		t.Fatalf("valid key: %d %s", code, body)
	}
	for _, header := range []string{"", "Basic " + live.Key, "Bearer nope", "Bearer wr_live_" + strings.Repeat("a", 32)} {
		if code, body := dataPlane(e.module, header); code != 401 || !strings.Contains(body, `"invalid_api_key"`) {
			t.Errorf("%q: %d %s", header, code, body)
		}
	}
	principal, err := e.module.Service().Verify(ctx, live.Key)
	if err != nil || len(principal.TokenSecret) != 32 || *principal.AppRPMLimit != 600 {
		t.Errorf("principal: %v", err)
	}

	// A change to the application applies to the next request.
	e.call(t, "PATCH", "/applications/"+app.ID.String(), `{"mode":"strict"}`, 200, nil)
	if _, body := dataPlane(e.module, "Bearer "+live.Key); body != "Support strict" {
		t.Errorf("after update: %s", body)
	}

	// last_used_at is written at most once a minute.
	lastUsed := func() time.Time {
		var at time.Time
		if err := e.db.Pool.QueryRow(ctx, `select last_used_at from api_keys where id = $1`, live.ID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	before := lastUsed()
	e.clock.advance(30 * time.Second)
	dataPlane(e.module, "Bearer "+live.Key)
	if !lastUsed().Equal(before) {
		t.Error("updated within a minute")
	}
	e.clock.advance(31 * time.Second)
	dataPlane(e.module, "Bearer "+live.Key)
	if !lastUsed().After(before) {
		t.Error("not updated after a minute")
	}

	// Expiry is checked on cached keys too.
	if code, _ := dataPlane(e.module, "Bearer "+test.Key); code != 200 {
		t.Fatalf("test key: %d", code)
	}
	e.clock.advance(2 * time.Hour)
	if code, _ := dataPlane(e.module, "Bearer "+test.Key); code != 401 {
		t.Errorf("expired key: %d", code)
	}

	var revoked APIKey
	e.call(t, "POST", "/keys/"+live.ID.String()+"/revoke", "", 200, &revoked)
	e.call(t, "POST", "/keys/"+live.ID.String()+"/revoke", "", 200, nil)
	e.call(t, "POST", "/keys/"+uuid.NewString()+"/revoke", "", 404, nil)
	if revoked.RevokedAt == nil {
		t.Error("no revocation time")
	}
	if code, _ := dataPlane(e.module, "Bearer "+live.Key); code != 401 {
		t.Errorf("revoked key: %d", code)
	}

	want := "application_created,api_key_created,api_key_created,application_updated,api_key_revoked"
	if got := strings.Join(e.audit.actions, ","); got != want {
		t.Errorf("audit = %s", got)
	}

	// A database failure is not reported as a bad key.
	e.db.Close()
	if code, body := dataPlane(e.module, "Bearer wr_live_"+strings.Repeat("b", 32)); code != 500 || !strings.Contains(body, "internal_error") {
		t.Errorf("database down: %d %s", code, body)
	}
}

func TestRevocationReachesOtherInstances(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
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

	e := setup(t)
	e.deps.Cache = client
	first, second := New(e.deps), New(e.deps)
	r := chi.NewRouter()
	first.Routes(r)
	e.handler = r
	done := make(chan struct{})
	go func() {
		defer close(done)
		second.Service().Listen(ctx)
	}()

	key := e.newKey(t, e.newApp(t, "Support"), `{"name":"k","kind":"live"}`)
	if code, _ := dataPlane(second, "Bearer "+key.Key); code != 200 {
		t.Fatalf("second instance: %d", code)
	}
	// The clock does not move, so only the event can end the cache entry. The
	// revoke repeats in case the subscription was not active yet.
	deadline := time.Now().Add(20 * time.Second)
	for {
		e.call(t, "POST", "/keys/"+key.ID.String()+"/revoke", "", 200, nil)
		time.Sleep(100 * time.Millisecond)
		if code, _ := dataPlane(second, "Bearer "+key.Key); code == 401 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("second instance still accepts the revoked key")
		}
	}
	cancel()
	<-done
}

func TestApplicationModels(t *testing.T) {
	ctx := context.Background()
	e := setup(t)
	provider, model := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := e.db.Pool.Exec(ctx, `insert into providers (id, slug, kind) values ($1, 'p', 'openai')`, provider); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Pool.Exec(ctx, `insert into models (id, slug, provider_id, provider_model, display_name) values ($1, 'm', $2, 'gpt', 'M')`, model, provider); err != nil {
		t.Fatal(err)
	}
	app, other := e.newApp(t, "Support"), e.newApp(t, "Claims")
	key := e.newKey(t, app, `{"name":"k","kind":"live"}`)
	base := "/applications/" + app.ID.String() + "/models"

	var list applicationModels
	e.call(t, "GET", base, "", 200, &list)
	if len(list.ModelIDs) != 0 {
		t.Errorf("new application has models %v", list.ModelIDs)
	}

	// The same model can serve two applications.
	e.call(t, "PUT", base+"/"+model.String(), "", 204, nil)
	e.call(t, "PUT", base+"/"+model.String(), "", 204, nil)
	e.call(t, "PUT", "/applications/"+other.ID.String()+"/models/"+model.String(), "", 204, nil)
	e.call(t, "GET", base, "", 200, &list)
	if len(list.ModelIDs) != 1 || list.ModelIDs[0] != model {
		t.Errorf("models %v", list.ModelIDs)
	}

	// The key sees it on the next request, without waiting for the cache.
	principal, err := e.module.Service().Verify(ctx, key.Key)
	if err != nil || len(principal.ModelIDs) != 1 {
		t.Fatalf("principal %v %v", principal.ModelIDs, err)
	}
	e.call(t, "DELETE", base+"/"+model.String(), "", 204, nil)
	if principal, err = e.module.Service().Verify(ctx, key.Key); err != nil || len(principal.ModelIDs) != 0 {
		t.Errorf("after removal %v %v", principal.ModelIDs, err)
	}
	e.call(t, "GET", "/applications/"+other.ID.String()+"/models", "", 200, &list)
	if len(list.ModelIDs) != 1 {
		t.Errorf("another application lost the model: %v", list.ModelIDs)
	}

	// Unknown model and unknown application.
	e.call(t, "PUT", base+"/"+uuid.NewString(), "", 400, nil)
	e.call(t, "PUT", "/applications/"+uuid.NewString()+"/models/"+model.String(), "", 404, nil)
	e.call(t, "PUT", base+"/not-an-id", "", 404, nil)
}
