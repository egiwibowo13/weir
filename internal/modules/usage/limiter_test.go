package usage_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

type at struct{ now time.Time }

func (c *at) Now() time.Time { return c.now }

func client(t *testing.T, url string) *cache.Client {
	t.Helper()
	c, err := cache.Open(url, prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func per(n int32) *int32 { return &n }

func TestLimiter(t *testing.T) {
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
	clock := &at{time.Date(2026, 3, 1, 10, 0, 15, 0, time.UTC)}
	limiter := usage.New(usage.Deps{Cache: client(t, url), Clock: clock}).Limiter()

	// The key limit and the application limit both count.
	principal := apps.Principal{ApplicationID: uuid.New(), APIKeyID: uuid.New(), KeyRPMLimit: per(5), AppRPMLimit: per(2)}
	for i := range 2 {
		if got := limiter.AllowRequest(ctx, principal); !got.OK || got.Unavailable {
			t.Fatalf("request %d: %+v", i+1, got)
		}
	}
	if got := limiter.AllowRequest(ctx, principal); got.OK || got.RetryAfter <= 0 || got.RetryAfter > time.Minute {
		t.Errorf("over the limit: %+v", got)
	}
	if got := limiter.AllowRequest(ctx, apps.Principal{}); !got.OK {
		t.Errorf("no limits: %+v", got)
	}

	app := uuid.New()
	first := limiter.TakeTokens(ctx, app, 80, 100)
	if !first.OK || first.Settle == nil {
		t.Fatalf("%+v", first)
	}
	// A refused request counts nothing, and may be tried in the next minute.
	if got := limiter.TakeTokens(ctx, app, 30, 100); got.OK || got.Settle != nil || got.RetryAfter != 45*time.Second {
		t.Errorf("over: %+v", got)
	}
	if got := limiter.TakeTokens(ctx, app, 20, 100); !got.OK {
		t.Errorf("exactly at the limit: %+v", got)
	}
	first.Settle(ctx, 10) // 30 of 100 are used now
	if got := limiter.TakeTokens(ctx, app, 70, 100); !got.OK {
		t.Errorf("after correction: %+v", got)
	}
	clock.now = clock.now.Add(time.Minute)
	if got := limiter.TakeTokens(ctx, app, 100, 100); !got.OK {
		t.Errorf("next minute: %+v", got)
	}

	// A request that ends in a later minute counts its output there.
	late := uuid.New()
	slow := limiter.TakeTokens(ctx, late, 10, 100)
	clock.now = clock.now.Add(time.Minute)
	slow.Settle(ctx, 110) // 100 more than estimated
	if got := limiter.TakeTokens(ctx, late, 1, 100); got.OK {
		t.Errorf("output of a long request was not counted: %+v", got)
	}

	// All keys carry the prefix of Weir.
	keys, err := client(t, url).Redis().Keys(ctx, "*").Result()
	if err != nil || len(keys) < 3 {
		t.Fatalf("%v %v", keys, err)
	}
	for _, key := range keys {
		if !strings.HasPrefix(key, "weir:") {
			t.Errorf("key %q", key)
		}
	}
}

// Redis going away and coming back opens and resolves one alert.
func TestRedisAlert(t *testing.T) {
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
	clock := &at{time.Now().UTC()}
	live := client(t, url)
	limiter := usage.New(usage.Deps{Cache: live, DB: database, Clock: clock}).Limiter()
	alerts := func(where string) (n int) {
		t.Helper()
		if err := database.Pool.QueryRow(ctx, `select count(*) from alerts where kind = 'redis_down' and `+where).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	waitFor := func(where string, want int) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); alerts(where) != want; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: %d alerts, want %d", where, alerts(where), want)
			}
		}
	}

	if err := live.Redis().Do(ctx, "client", "pause", "1000", "all").Err(); err != nil {
		t.Fatal(err)
	}
	if ok, _, err := limiter.Allow(ctx, "weir:test", 1); !ok || err == nil {
		t.Fatalf("paused: ok %v, err %v", ok, err)
	}
	// Left alone for a moment.
	if ok, _, err := limiter.Allow(ctx, "weir:test", 1); !ok || err == nil {
		t.Fatalf("still left alone: ok %v, err %v", ok, err)
	}
	waitFor("resolved_at is null", 1)

	time.Sleep(1100 * time.Millisecond)
	clock.now = clock.now.Add(2 * time.Second)
	if _, _, err := limiter.Allow(ctx, "weir:test", 10); err != nil {
		t.Fatal(err)
	}
	waitFor("resolved_at is not null", 1)
	waitFor("resolved_at is null", 0)

	// An alert left open by an outage before a restart is resolved.
	if err := usage.New(usage.Deps{DB: database}).Service().OpenAlert(ctx, "redis_down", "warning", "left over", "system", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	restarted := usage.New(usage.Deps{Cache: client(t, url), DB: database}).Limiter()
	if _, _, err := restarted.Allow(ctx, "weir:test", 10); err != nil {
		t.Fatal(err)
	}
	waitFor("resolved_at is null", 0)
}
