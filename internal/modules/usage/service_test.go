package usage

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/usage/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

func TestAlerts(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	svc := New(Deps{DB: database, Clock: clock.System{}}).Service()
	ref, other := uuid.New(), uuid.New()
	open := func(id uuid.UUID) {
		if err := svc.OpenAlert(ctx, "provider_down", "critical", "Provider a is not responding", "provider", id); err != nil {
			t.Error(err)
		}
	}
	count := func() int {
		rows, err := dbgen.New(database.Pool).ListOpenAlerts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}

	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { open(ref) }) // instances noticing the same outage
	}
	wg.Wait()
	open(other)
	if got := count(); got != 2 {
		t.Fatalf("%d open alerts", got)
	}
	if err := svc.ResolveAlerts(ctx, "provider_down", ref); err != nil {
		t.Fatal(err)
	}
	if got := count(); got != 1 {
		t.Fatalf("%d open alerts after resolve", got)
	}
	open(ref)
	if got := count(); got != 2 {
		t.Fatalf("%d open alerts after a new outage", got)
	}
}
