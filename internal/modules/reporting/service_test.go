package reporting

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

var now = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

type fixedClock struct{ at time.Time }

func (c *fixedClock) Now() time.Time { return c.at }

// classifier stands in for the privacy module.
type classifier struct{}

func (classifier) Classify(_ context.Context, result privacy.ScanResult, _ privacy.DataClass) (privacy.Classification, error) {
	if result.Texts[0][0].Type == "ID_NIK" {
		return privacy.Classification{Class: privacy.ClassRestricted}, nil
	}
	return privacy.Classification{Class: privacy.ClassConfidential}, nil
}

func (classifier) Types(context.Context) ([]string, error) { return nil, nil }

func migrated(t *testing.T) *db.DB {
	t.Helper()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(context.Background()); err != nil {
		t.Fatal(err)
	}
	return database
}

func get(database *db.DB, query string) *httptest.ResponseRecorder {
	m := New(Deps{DB: database, Clock: &fixedClock{now}, Classifier: classifier{}})
	r := chi.NewRouter()
	m.Routes(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/overview"+query, nil))
	return rec
}

type fixtures struct{ app, cloudModel, localModel uuid.UUID }

func seedCatalog(t *testing.T, database *db.DB) fixtures {
	t.Helper()
	f := fixtures{app: uuid.New(), cloudModel: uuid.New(), localModel: uuid.New()}
	project, cloud, local := uuid.New(), uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := database.Pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into projects (id, name) values ($1, 'default')`, project)
	exec(`insert into applications (id, project_id, name, mode, token_secret_enc) values ($1, $2, 'Support Copilot', 'balanced', 'x')`, f.app, project)
	exec(`insert into providers (id, slug, kind, health, health_latency_ms) values ($1, 'anthropic', 'anthropic', 'healthy', 412)`, cloud)
	exec(`insert into providers (id, slug, kind) values ($1, 'local', 'ollama')`, local)
	exec(`insert into providers (id, slug, kind, enabled) values ($1, 'old', 'openai', false)`, uuid.New())
	exec(`insert into models (id, slug, provider_id, provider_model, display_name) values ($1, 'sonnet', $2, 'sonnet', 'Claude Sonnet')`, f.cloudModel, cloud)
	exec(`insert into models (id, slug, provider_id, provider_model, display_name) values ($1, 'llama', $2, 'llama', 'Llama')`, f.localModel, local)
	return f
}

func seedEvents(t *testing.T, database *db.DB, f fixtures) {
	t.Helper()
	clock := &fixedClock{}
	trail := audit.New(audit.Deps{DB: database, Clock: clock})
	write := func(ago time.Duration, ev audit.Event) {
		clock.at = now.Add(-ago)
		ev.Kind, ev.ApplicationID = audit.KindRequest, &f.app
		trail.Writer().Write(ev)
	}
	ms := func(n int) *time.Duration { d := time.Duration(n) * time.Millisecond; return &d }
	cost := decimal.RequireFromString("0.5")

	write(50*time.Hour, audit.Event{Decision: "allowed", DataClass: "public"})
	write(30*time.Hour, audit.Event{Decision: "masked", DataClass: "confidential"})
	write(29*time.Hour, audit.Event{Decision: "allowed", DataClass: "public"})
	write(24*time.Hour-time.Minute, audit.Event{Decision: "error", DataClass: "internal"})
	write(4*time.Hour, audit.Event{Decision: "rate_limited"})
	write(3*time.Hour, audit.Event{Decision: "allowed", DataClass: "internal", LatencyWeir: ms(8), CostUSD: &cost, ModelID: &f.cloudModel})
	write(2*time.Hour, audit.Event{Decision: "blocked", DataClass: "confidential", LatencyWeir: ms(5),
		Detections: []audit.Detection{{Type: "SECRET_API_KEY", Count: 1}}})
	write(90*time.Minute, audit.Event{Decision: "kept_local", DataClass: "restricted", LatencyWeir: ms(20), ModelID: &f.localModel,
		Detections: []audit.Detection{{Type: "ID_NIK", Count: 1}}})
	write(30*time.Minute, audit.Event{Decision: "masked", DataClass: "confidential", LatencyWeir: ms(10), ModelID: &f.cloudModel,
		Detections: []audit.Detection{{Type: "EMAIL", Count: 2}}})
	clock.at = now.Add(-time.Minute)
	trail.Writer().Write(audit.Event{Kind: audit.KindAdmin, Action: "application_created"})
	trail.Flush(context.Background())
}

func TestOverview(t *testing.T) {
	database := migrated(t)
	svc := New(Deps{DB: database, Clock: &fixedClock{now}, Classifier: classifier{}}).Service()
	ctx := context.Background()

	t.Run("without requests", func(t *testing.T) {
		rec := get(database, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		for _, want := range []string{
			`"has_requests":false`, `"requests":{"value":0,"previous":0}`, `"estimated_cost_usd":null`,
			`"top_detections":[]`, `"recent":[]`, `"providers":[]`, `"overhead_p95_ms":null`,
		} {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("missing %s in %s", want, rec.Body)
			}
		}
	})

	f := seedCatalog(t, database)
	seedEvents(t, database, f)

	t.Run("last day", func(t *testing.T) {
		got, err := svc.Overview(ctx, "24h")
		if err != nil {
			t.Fatal(err)
		}
		if !got.HasRequests {
			t.Error("has no requests")
		}
		for name, c := range map[string]struct{ got, want Metric }{
			"requests":   {got.Requests, Metric{6, 2}},
			"protected":  {got.Protected, Metric{3, 1}},
			"kept local": {got.KeptLocal, Metric{1, 0}},
			"blocked":    {got.Blocked, Metric{1, 0}},
		} {
			if c.got != c.want {
				t.Errorf("%s = %+v, want %+v", name, c.got, c.want)
			}
		}
		if got.EstimatedCostUSD == nil || *got.EstimatedCostUSD != "0.500000" {
			t.Errorf("cost = %v", got.EstimatedCostUSD)
		}

		if len(got.Traffic) != 24 {
			t.Fatalf("%d buckets", len(got.Traffic))
		}
		var sum TrafficBucket
		for _, b := range got.Traffic {
			sum.Allowed += b.Allowed
			sum.Masked += b.Masked
			sum.KeptLocal += b.KeptLocal
			sum.Blocked += b.Blocked
		}
		// The rate limited request is not counted.
		if want := (TrafficBucket{Allowed: 2, Masked: 1, KeptLocal: 1, Blocked: 1}); sum != want {
			t.Errorf("traffic = %+v", sum)
		}
		if got.Traffic[0].Allowed != 1 || got.Traffic[23].Masked != 1 {
			t.Errorf("first %+v last %+v", got.Traffic[0], got.Traffic[23])
		}

		wantTypes := []DetectionTotal{
			{Type: "EMAIL", Count: 2, DataClass: "confidential"},
			{Type: "ID_NIK", Count: 1, DataClass: "restricted"},
			{Type: "SECRET_API_KEY", Count: 1, DataClass: "confidential"},
		}
		if !reflect.DeepEqual(got.TopDetections, wantTypes) {
			t.Errorf("detections = %+v", got.TopDetections)
		}

		var recent []string
		for _, r := range got.Recent {
			model := "none"
			if r.Model != nil {
				model = *r.Model
			}
			recent = append(recent, r.Application+"/"+r.Decision+"/"+model)
		}
		wantRecent := []string{
			"Support Copilot/masked/Claude Sonnet",
			"Support Copilot/kept_local/Llama on Ollama",
			"Support Copilot/blocked/none",
			"Support Copilot/allowed/Claude Sonnet",
			"Support Copilot/error/none",
		}
		if !reflect.DeepEqual(recent, wantRecent) {
			t.Errorf("recent = %v", recent)
		}

		if len(got.Providers) != 2 || got.Providers[0].Slug != "anthropic" || got.Providers[0].Health != "healthy" ||
			got.Providers[0].LatencyMS == nil || *got.Providers[0].LatencyMS != 412 || got.Providers[1].LatencyMS != nil {
			t.Errorf("providers = %+v", got.Providers)
		}
		if got.OverheadP95MS == nil || *got.OverheadP95MS != 20 {
			t.Errorf("overhead = %v", got.OverheadP95MS)
		}
	})

	t.Run("longer ranges", func(t *testing.T) {
		for rangeName, buckets := range map[string]int{"7d": 7, "30d": 30} {
			got, err := svc.Overview(ctx, rangeName)
			if err != nil {
				t.Fatal(err)
			}
			if got.Requests != (Metric{9, 0}) || len(got.Traffic) != buckets {
				t.Errorf("%s: %+v, %d buckets", rangeName, got.Requests, len(got.Traffic))
			}
		}
	})
}

func TestUnknownRange(t *testing.T) {
	rec := get(nil, "?range=1y")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "validation_failed") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestTraffic(t *testing.T) {
	database := migrated(t)
	svc := New(Deps{DB: database, Clock: &fixedClock{now}, Classifier: classifier{}}).Service()
	ctx := context.Background()
	f := seedCatalog(t, database)

	clock := &fixedClock{}
	trail := audit.New(audit.Deps{DB: database, Clock: clock})
	ms := func(n int) *time.Duration { d := time.Duration(n) * time.Millisecond; return &d }
	write := func(ago time.Duration, ev audit.Event) {
		clock.at = now.Add(-ago)
		ev.Kind, ev.ApplicationID = audit.KindRequest, &f.app
		trail.Writer().Write(ev)
	}
	write(48*time.Hour, audit.Event{Decision: "allowed", RouteName: "default", ModelID: &f.cloudModel, LatencyModel: ms(9000)})
	write(3*time.Hour, audit.Event{Decision: "allowed", RouteName: "default", ModelID: &f.cloudModel, LatencyModel: ms(100)})
	write(2*time.Hour, audit.Event{Decision: "masked", RouteName: "default", ModelID: &f.cloudModel, LatencyModel: ms(300)})
	write(time.Hour, audit.Event{Decision: "rate_limited", RouteName: "default", ModelID: &f.cloudModel, LatencyModel: ms(5000)})
	write(time.Hour, audit.Event{Decision: "kept_local", RouteName: "local", ModelID: &f.localModel})
	write(time.Hour, audit.Event{Decision: "blocked"})
	trail.Flush(ctx)

	routes, err := svc.RouteRequests(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(routes, map[string]int64{"default": 2, "local": 1}) {
		t.Errorf("routes: %v", routes)
	}
	latency, err := svc.ModelLatencyP95(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(latency, map[uuid.UUID]int32{f.cloudModel: 300}) {
		t.Errorf("latency: %v", latency)
	}
}

func TestRequestShapes24h(t *testing.T) {
	database := migrated(t)
	f := seedCatalog(t, database)
	clock := &fixedClock{}
	trail := audit.New(audit.Deps{DB: database, Clock: clock})
	write := func(ago time.Duration, ev audit.Event) {
		clock.at = now.Add(-ago)
		ev.Kind, ev.ApplicationID = audit.KindRequest, &f.app
		trail.Writer().Write(ev)
	}
	email := []audit.Detection{{Type: "EMAIL", Count: 2}}
	both := []audit.Detection{{Type: "PHONE", Count: 1}, {Type: "EMAIL", Count: 1}}
	base := audit.Event{Mode: "balanced", RouteName: "main", DataClass: "confidential", Decision: "masked"}
	with := func(mutate func(*audit.Event)) audit.Event {
		ev := base
		mutate(&ev)
		return ev
	}
	// Events go in oldest first, as the chain keeps them in order.
	write(30*time.Hour, with(func(e *audit.Event) { e.Detections = email }))
	write(6*time.Hour, with(func(e *audit.Event) { e.RouteName = "" }))
	write(5*time.Hour, with(func(e *audit.Event) { e.Decision = "rate_limited" }))
	write(4*time.Hour, with(func(e *audit.Event) { e.DataClass, e.Decision = "public", "allowed" }))
	write(3*time.Hour, with(func(e *audit.Event) { e.Detections = both }))
	write(2*time.Hour, with(func(e *audit.Event) { e.Detections = email }))
	write(time.Hour, with(func(e *audit.Event) { e.Detections = email }))
	trail.Flush(context.Background())

	got, err := New(Deps{DB: database, Clock: &fixedClock{now}, Classifier: classifier{}}).Service().RequestShapes24h(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int64{}
	for _, s := range got {
		counts[s.DataClass+"/"+strings.Join(s.Types, ",")] = s.Count
	}
	want := map[string]int64{"confidential/EMAIL": 2, "confidential/EMAIL,PHONE": 1, "public/": 1}
	if !reflect.DeepEqual(counts, want) {
		t.Errorf("shapes = %v, want %v", counts, want)
	}
}
