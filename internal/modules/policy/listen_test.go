package policy

import (
	"context"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

// TestPublishReachesOtherInstances publishes on one instance and expects the
// other to use it within a second (plan 8.3).
func TestPublishReachesOtherInstances(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	container, err := redis.Run(ctx, "redis:7-alpine")
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	url, err := container.ConnectionString(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client := func() *cache.Client {
		c, err := cache.Open(url, prometheus.NewRegistry())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	publisher := New(Deps{DB: database, Cache: client(), Clock: clock.System{}}).Service()
	other := New(Deps{DB: database, Cache: client(), Clock: clock.System{}})
	if err := publisher.SyncFiles(ctx, [][]byte{[]byte("policies: []")}); err != nil {
		t.Fatal(err)
	}

	listening, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		other.Listen(listening)
	}()
	defer func() {
		stop()
		<-done
	}()

	in := Input{Mode: "balanced", DataClass: "public", MaxClass: "public"}
	version := func() int {
		d, err := other.Service().Evaluate(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return d.Version
	}
	if got := version(); got != 1 {
		t.Fatalf("version %d", got)
	}
	// Publish again until the subscriber is connected, then measure.
	deadline := time.Now().Add(10 * time.Second)
	sources := []string{"policies: []\n", "policies: []\n\n"}
	for i := 0; version() < 3; i++ {
		if time.Now().After(deadline) {
			t.Fatalf("still on version %d", version())
		}
		if err := publisher.SyncFiles(ctx, [][]byte{[]byte(sources[i%2])}); err != nil {
			t.Fatal(err)
		}
		tick := time.After(time.Second)
		for waiting := true; waiting && version() < 2+i; {
			select {
			case <-tick:
				waiting = false
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
}
