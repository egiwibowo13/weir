package connect

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

const secretKey = "sk-very-secret-key"

type fixedProject uuid.UUID

func (p fixedProject) DefaultProjectID(context.Context) (uuid.UUID, error) { return uuid.UUID(p), nil }

// recorder keeps the audit events a test causes.
type recorder struct {
	mu     sync.Mutex
	events []audit.Event
}

func (r *recorder) Write(ev audit.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
}

func (r *recorder) count(action string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, ev := range r.events {
		if ev.Action == action {
			n++
		}
	}
	return n
}

func (r *recorder) total() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.events)
}

// failingKeys makes the last step of a connection fail.
type failingKeys struct{ apps.Service }

func (failingKeys) CreateKey(context.Context, uuid.UUID, apps.NewKey) (apps.CreatedKey, error) {
	return apps.CreatedKey{}, errors.New("key store is down")
}

type env struct {
	db      *db.DB
	catalog catalog.Service
	apps    apps.Service
	svc     Service
	audit   *recorder
}

func newEnv(t *testing.T, wrap func(apps.Service) apps.Service) *env {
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
	events := &recorder{}
	catalogModule := catalog.New(catalog.Deps{DB: database, Crypto: cipher, Clock: clock.System{}, Audit: events})
	appsModule := apps.New(apps.Deps{DB: database, Crypto: cipher, Clock: clock.System{}, Audit: events, Projects: fixedProject(project)})
	catalogModule.UseApplications(appsModule)
	appsService := appsModule.Service()
	if wrap != nil {
		appsService = wrap(appsService)
	}
	connectModule := New(Deps{Catalog: catalogModule.Service(), Apps: appsService})
	return &env{
		db: database, catalog: catalogModule.Service(), apps: appsModule.Service(), svc: connectModule.Service(),
		audit: events,
	}
}

func (e *env) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := e.db.Pool.QueryRow(context.Background(), `select count(*) from `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) credentials(t *testing.T, id uuid.UUID) []byte {
	t.Helper()
	var enc []byte
	if err := e.db.Pool.QueryRow(context.Background(), `select credentials_enc from providers where id = $1`, id).Scan(&enc); err != nil {
		t.Fatal(err)
	}
	return enc
}

func request(name, kind, model string) Request {
	key := secretKey
	return Request{ApplicationName: name, ProviderKind: kind, APIKey: &key, Model: model}
}

func (e *env) connect(t *testing.T, name string) Connection {
	t.Helper()
	out, err := e.svc.Connect(context.Background(), request(name, "openai", "gpt-4o"))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func statusOf(err error) (int, string) {
	var apiErr *apierror.Error
	if errors.As(err, &apiErr) {
		return apiErr.Status, apiErr.Code
	}
	return 0, ""
}

func TestConnectGivesEachApplicationItsOwnChain(t *testing.T) {
	e := newEnv(t, nil)
	first := e.connect(t, "Support Bot")
	second := e.connect(t, "Claims Bot")

	if first.Provider.ID == second.Provider.ID || first.Model.ID == second.Model.ID || first.Route.ID == second.Route.ID {
		t.Fatal("two applications must not share any entity")
	}
	if first.Provider.Slug != "support-bot-openai" || first.Model.Slug != "support-bot-gpt-4o" || first.Route.Name != "support-bot" {
		t.Fatalf("unexpected names %q %q %q", first.Provider.Slug, first.Model.Slug, first.Route.Name)
	}
	if first.Model.MaxClass != "internal" || first.Model.ProviderModel != "gpt-4o" {
		t.Fatalf("unexpected model %+v", first.Model)
	}
	if e.count(t, "providers") != 2 || e.count(t, "models") != 2 || e.count(t, "routes") != 2 {
		t.Fatal("each call must create its own provider, model and route")
	}
	// The same key, entered twice, is stored twice.
	if string(e.credentials(t, first.Provider.ID)) == string(e.credentials(t, second.Provider.ID)) {
		t.Fatal("the credentials must be separate rows")
	}
	if !first.Provider.HasCredentials || first.Key.Key == "" || first.Application.KeyCount != 1 {
		t.Fatalf("unexpected result %+v", first)
	}
	setup, err := e.svc.Setup(context.Background(), second.Application.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(setup.RouteSharedWith)+len(setup.ModelSharedWith)+len(setup.ProviderSharedWith) != 0 {
		t.Fatalf("an application of its own shares nothing: %+v", setup)
	}
}

func TestConnectNamesDoNotClash(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	// Names that collide with what the second call would pick.
	if _, err := e.catalog.CreateProvider(ctx, catalog.NewProvider{Slug: "bot-openai", Kind: "ollama", BaseURL: ptr("http://localhost:11434")}); err != nil {
		t.Fatal(err)
	}
	other, err := e.catalog.CreateProvider(ctx, catalog.NewProvider{Slug: "other", Kind: "ollama", BaseURL: ptr("http://localhost:11434")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.catalog.CreateModel(ctx, catalog.NewModel{
		Slug: "bot-gpt-4o", ProviderID: other.ID, ProviderModel: "x", DisplayName: "x", MaxClass: "internal",
	}); err != nil {
		t.Fatal(err)
	}
	// A route that already uses the slug that the model would get.
	out := e.connect(t, "Bot")
	if out.Provider.Slug != "bot-openai-2" || out.Model.Slug != "bot-gpt-4o-2" || out.Route.Name != "bot" {
		t.Fatalf("unexpected names %q %q %q", out.Provider.Slug, out.Model.Slug, out.Route.Name)
	}
	// An application named like an existing model gets a route with a suffix.
	again := e.connect(t, "bot-gpt-4o")
	if again.Route.Name != "bot-gpt-4o-3" {
		t.Fatalf("unexpected route %q", again.Route.Name)
	}
}

func ptr[T any](v T) *T { return &v }

func TestConnectChecksBeforeCreating(t *testing.T) {
	e := newEnv(t, nil)
	e.connect(t, "Chat")
	before := e.audit.total()
	missingKey := Request{ApplicationName: "Other", ProviderKind: "anthropic", Model: "claude-x"}
	badMode := request("Other", "openai", "gpt-4o")
	badMode.Mode = "paranoid"

	tests := []struct {
		name string
		in   Request
		want int
		code string
	}{
		{"name taken", request("Chat", "openai", "gpt-4o"), http.StatusConflict, "name_taken"},
		{"name empty", request(" ", "openai", "gpt-4o"), http.StatusBadRequest, "validation_failed"},
		{"no kind", request("Other", "", "gpt-4o"), http.StatusBadRequest, "validation_failed"},
		{"no model", request("Other", "openai", ""), http.StatusBadRequest, "validation_failed"},
		{"invalid mode", badMode, http.StatusBadRequest, "validation_failed"},
		{"key missing", missingKey, http.StatusBadRequest, "validation_failed"},
		{"unknown kind", request("Other", "nope", "x"), http.StatusBadRequest, "validation_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := e.svc.Connect(context.Background(), tt.in)
			if status, code := statusOf(err); status != tt.want || code != tt.code {
				t.Fatalf("got %v, want %d %s", err, tt.want, tt.code)
			}
			if e.count(t, "providers") != 1 || e.count(t, "models") != 1 || e.count(t, "routes") != 1 || e.count(t, "applications") != 1 {
				t.Fatal("a failed call left something behind")
			}
		})
	}
	if e.audit.total() != before {
		t.Fatal("a call that fails the checks must not write audit events")
	}
}

func TestConnectRollsBackWhenTheKeyFails(t *testing.T) {
	e := newEnv(t, func(s apps.Service) apps.Service { return failingKeys{s} })
	plain := New(Deps{Catalog: e.catalog, Apps: e.apps}).Service()
	existing, err := plain.Connect(context.Background(), request("Existing", "openai", "gpt-4o"))
	if err != nil {
		t.Fatal(err)
	}
	before := e.credentials(t, existing.Provider.ID)

	_, err = e.svc.Connect(context.Background(), request("New App", "openai", "gpt-4o"))
	if err == nil {
		t.Fatal("expected the key step to fail")
	}
	// The application is hidden, not removed. Its chain is gone.
	if e.count(t, "providers") != 1 || e.count(t, "models") != 1 || e.count(t, "routes") != 1 {
		t.Fatal("the failed call left a provider, model or route behind")
	}
	if taken, err := e.apps.NameTaken(context.Background(), "New App"); err != nil || taken {
		t.Fatalf("the application name must be free again: %v %v", taken, err)
	}
	if string(e.credentials(t, existing.Provider.ID)) != string(before) {
		t.Fatal("the provider of another application changed")
	}
	if e.audit.count("provider_deleted") != 1 || e.audit.count("application_deleted") != 1 {
		t.Fatal("the rollback must be audited")
	}
}

func TestConnectWritesAnAuditEventForEachEntity(t *testing.T) {
	e := newEnv(t, nil)
	e.connect(t, "Audited")
	for _, action := range []string{"provider_created", "model_created", "route_created", "application_created", "api_key_created"} {
		if n := e.audit.count(action); n != 1 {
			t.Errorf("%s written %d times", action, n)
		}
	}
	for _, ev := range e.audit.events {
		if ev.Details != nil {
			t.Errorf("event %s carries details", ev.Action)
		}
	}
}

func TestConnectCopiesThePostureOfTheSameKind(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	err := e.catalog.SyncFile(ctx, catalog.FileCatalog{
		Providers: map[string]config.Provider{
			"main": {Kind: "openai", APIKey: "sk-file", Posture: config.Posture{
				Location: "eu", ZeroRetention: "enabled", TrainingUse: "no",
			}},
		},
		Models: map[string]config.Model{}, Routes: map[string]config.Route{},
	})
	if err != nil {
		t.Fatal(err)
	}
	out := e.connect(t, "Posture App")
	p := out.Provider.Posture
	if p.ZeroRetention != "enabled" || p.TrainingUse != "no" || p.Location != "eu" {
		t.Fatalf("posture was not copied: %+v", p)
	}
	if p.VerifiedAt != nil || out.Provider.ManagedByFile {
		t.Fatal("the copy must be unverified and not managed by the file")
	}
	// Another kind starts from the defaults.
	other, err := e.svc.Connect(ctx, request("Claude App", "anthropic", "claude-x"))
	if err != nil {
		t.Fatal(err)
	}
	if other.Provider.Posture.ZeroRetention != "not_set" || other.Provider.Posture.TrainingUse != "unknown" {
		t.Fatalf("unexpected defaults %+v", other.Provider.Posture)
	}
}

// shared makes a second application use the chain of the first, as applications
// did before each one owned its chain.
func (e *env) shared(t *testing.T, name string, with Connection) apps.Application {
	t.Helper()
	app, err := e.apps.CreateApplication(context.Background(), apps.NewApplication{
		Name: name, Mode: "balanced", DefaultRouteID: &with.Route.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestOwnProviderCopiesTheChain(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	alpha := e.connect(t, "Alpha")
	beta := e.shared(t, "Beta", alpha)

	view, err := e.svc.Setup(ctx, beta.ID)
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string][]string{
		"route": view.RouteSharedWith, "model": view.ModelSharedWith, "provider": view.ProviderSharedWith,
	} {
		if !slices.Equal(got, []string{"Alpha"}) {
			t.Fatalf("%s shared with %v", name, got)
		}
	}

	own, err := e.svc.OwnProvider(ctx, beta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if own.Provider.ID == alpha.Provider.ID || own.Model.ID == alpha.Model.ID || own.Route.ID == alpha.Route.ID {
		t.Fatal("the copy must not reuse the shared entities")
	}
	if own.Provider.Slug != "beta-openai" || own.Model.Slug != "beta-gpt-4o" || own.Route.Name != "beta" {
		t.Fatalf("unexpected names %q %q %q", own.Provider.Slug, own.Model.Slug, own.Route.Name)
	}
	if !own.Provider.HasCredentials || own.Provider.Posture.VerifiedAt != nil {
		t.Fatalf("unexpected provider %+v", own.Provider)
	}
	copied, original := e.credentials(t, own.Provider.ID), e.credentials(t, alpha.Provider.ID)
	if len(copied) == 0 || string(copied) != string(original) {
		t.Fatal("the encrypted credential must be copied inside the server")
	}
	for _, view := range []SetupView{mustSetup(t, e, beta.ID), mustSetup(t, e, alpha.Application.ID)} {
		if len(view.RouteSharedWith)+len(view.ModelSharedWith)+len(view.ProviderSharedWith) != 0 {
			t.Fatalf("nothing is shared any more: %+v", view)
		}
	}
	// Alpha keeps its chain.
	if got := mustSetup(t, e, alpha.Application.ID); got.Provider.ID != alpha.Provider.ID || got.Route.ID != alpha.Route.ID {
		t.Fatal("the first application changed")
	}

	entities := e.count(t, "providers") + e.count(t, "models") + e.count(t, "routes")
	again, err := e.svc.OwnProvider(ctx, beta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Provider.ID != own.Provider.ID || again.Route.ID != own.Route.ID ||
		e.count(t, "providers")+e.count(t, "models")+e.count(t, "routes") != entities {
		t.Fatal("a chain of its own is returned as it is")
	}
	if _, err := e.svc.OwnProvider(ctx, uuid.New()); !errors.Is(err, apps.ErrApplicationNotFound) {
		t.Fatalf("unknown application: %v", err)
	}
}

func mustSetup(t *testing.T, e *env, id uuid.UUID) SetupView {
	t.Helper()
	view, err := e.svc.Setup(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestApplicationDeletedRemovesTheChain(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	alpha := e.connect(t, "Alpha")
	beta := e.shared(t, "Beta", alpha)
	gamma := e.connect(t, "Gamma")

	remove := func(app apps.Application) {
		t.Helper()
		if err := e.apps.DeleteApplication(ctx, app.ID); err != nil {
			t.Fatal(err)
		}
		e.svc.ApplicationDeleted(ctx, app)
	}

	// Beta shares the chain of Alpha, so nothing goes.
	remove(beta)
	if e.count(t, "providers") != 2 || e.count(t, "models") != 2 || e.count(t, "routes") != 2 {
		t.Fatal("a chain that another application uses must stay")
	}
	// Gamma owns its chain, so all of it goes.
	remove(gamma.Application)
	if e.count(t, "providers") != 1 || e.count(t, "models") != 1 || e.count(t, "routes") != 1 {
		t.Fatalf("the chain of Gamma stays: %d %d %d", e.count(t, "providers"), e.count(t, "models"), e.count(t, "routes"))
	}
	if _, err := e.catalog.GetProvider(ctx, alpha.Provider.ID); err != nil {
		t.Fatalf("the provider of Alpha is gone: %v", err)
	}
	remove(alpha.Application)
	if e.count(t, "providers")+e.count(t, "models")+e.count(t, "routes") != 0 {
		t.Fatal("the last application takes its chain with it")
	}
}

func TestApplicationDeletedKeepsWhatTheFileManages(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	timeout, retries := 5000, 0
	err := e.catalog.SyncFile(ctx, catalog.FileCatalog{
		Providers: map[string]config.Provider{
			"main": {Kind: "openai", APIKey: "sk-file", Posture: config.Posture{ZeroRetention: "not_set", TrainingUse: "unknown"}},
		},
		Models: map[string]config.Model{"m": {Provider: "main", Model: "gpt-4o", DisplayName: "M", MaxClass: "internal"}},
		Routes: map[string]config.Route{"chat": {Primary: "m", TimeoutMS: &timeout, MaxRetries: &retries}},
	})
	if err != nil {
		t.Fatal(err)
	}
	route, err := e.catalog.GetRoute(ctx, mustRouteID(t, e, "chat"))
	if err != nil {
		t.Fatal(err)
	}
	app, err := e.apps.CreateApplication(ctx, apps.NewApplication{Name: "Legacy", Mode: "balanced", DefaultRouteID: &route.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.apps.DeleteApplication(ctx, app.ID); err != nil {
		t.Fatal(err)
	}
	e.svc.ApplicationDeleted(ctx, app)
	if e.count(t, "providers") != 1 || e.count(t, "models") != 1 || e.count(t, "routes") != 1 {
		t.Fatal("entities from weir.yaml must stay")
	}
}

func mustRouteID(t *testing.T, e *env, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.db.Pool.QueryRow(context.Background(), `select id from routes where name = $1`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
