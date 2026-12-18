package catalog

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/catalog/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

type fakeAlerts struct {
	opened, resolved int
	fail             error
}

func (f *fakeAlerts) OpenAlert(context.Context, string, string, string, string, uuid.UUID) error {
	if f.fail != nil {
		return f.fail
	}
	f.opened++
	return nil
}

func (f *fakeAlerts) ResolveAlerts(context.Context, string, uuid.UUID) error {
	if f.fail != nil {
		return f.fail
	}
	f.resolved++
	return nil
}

func TestHealthTransitions(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}

	var delay atomic.Int64
	var dead atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(time.Duration(delay.Load()))
		if dead.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	t.Cleanup(server.Close)

	module := New(Deps{DB: database, Crypto: cipher, Clock: clock.System{}})
	posture := config.Posture{ZeroRetention: "local_only", TrainingUse: "no"}
	err = module.Service().SyncFile(ctx, FileCatalog{Providers: map[string]config.Provider{
		"local": {Kind: "ollama", BaseURL: server.URL, Posture: posture},
	}})
	if err != nil {
		t.Fatal(err)
	}
	alerts := &fakeAlerts{}
	m := newMonitor(module.svc, alerts)
	m.slow, m.timeout = 200*time.Millisecond, 2*time.Second

	q := dbgen.New(database.Pool)
	step := func(name string, want dbgen.HealthStatus, opened, resolved int) {
		t.Helper()
		m.check(ctx)
		providers, err := q.ListProviders(ctx)
		if err != nil {
			t.Fatal(err)
		}
		p := providers[0]
		if p.Health != want || alerts.opened != opened || alerts.resolved != resolved {
			t.Fatalf("%s: health %s, opened %d, resolved %d", name, p.Health, alerts.opened, alerts.resolved)
		}
	}

	step("answers", dbgen.HealthStatusHealthy, 0, 0)
	delay.Store(int64(300 * time.Millisecond))
	step("slow", dbgen.HealthStatusSlow, 0, 0)
	delay.Store(0)

	dead.Store(true)
	step("first failure keeps the status", dbgen.HealthStatusSlow, 0, 0)
	step("second failure", dbgen.HealthStatusSlow, 0, 0)
	alerts.fail = errors.New("no database")
	step("alert fails, status waits", dbgen.HealthStatusSlow, 0, 0)
	alerts.fail = nil
	step("down", dbgen.HealthStatusDown, 1, 0)
	step("still down, no second alert", dbgen.HealthStatusDown, 1, 0)

	dead.Store(false)
	step("recovers", dbgen.HealthStatusHealthy, 1, 1)

	// A success in between starts the count again.
	for _, down := range []bool{true, true, false, true, true} {
		dead.Store(down)
		step("interrupted", dbgen.HealthStatusHealthy, 1, 1)
	}

	// A timeout counts as a failure.
	dead.Store(false)
	delay.Store(int64(100 * time.Millisecond))
	m.timeout = 20 * time.Millisecond
	step("timeout", dbgen.HealthStatusDown, 2, 1)

	if _, err := database.Pool.Exec(ctx, `update providers set enabled = false`); err != nil {
		t.Fatal(err)
	}
	step("disabled", dbgen.HealthStatusUnknown, 2, 2)
	step("disabled stays", dbgen.HealthStatusUnknown, 2, 2)
}

func TestMonitorStops(t *testing.T) {
	database := dbtest.Start(t)
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	run := New(Deps{DB: database, Clock: clock.System{}}).Monitor(&fakeAlerts{})
	done := make(chan struct{})
	go func() { run(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("monitor did not stop")
	}
}
