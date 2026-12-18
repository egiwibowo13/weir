package gateway

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/config"
)

func limiterFor(t *testing.T, url string, e *privacyEnv) usage.Limiter {
	t.Helper()
	client, err := cache.Open(url, prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return usage.New(usage.Deps{Cache: client, DB: e.database}).Limiter()
}

// limited sets the limits before the first request, as keys are cached.
func limited(t *testing.T, e *privacyEnv, column, mode string, value int) {
	t.Helper()
	_, err := e.database.Pool.Exec(context.Background(), `update applications set `+column+` = $1 where name = $2`, value, mode)
	if err != nil {
		t.Fatal(err)
	}
}

func TestRateLimits(t *testing.T) {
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
	e := privacySetup(t, config.NER{})
	e.cloud.usage = `,"usage":{"prompt_tokens":5,"completion_tokens":5,"total_tokens":10}`
	limited(t, e, "rpm_limit", "balanced", 3)
	limited(t, e, "tpm_limit", "monitor", 100)

	// Two instances that share Redis share the limits.
	one, two := e.serve(limiterFor(t, url, e)), e.serve(limiterFor(t, url, e))
	send := func(instance, mode, content string) reply {
		e.url = instance
		return e.post(t, mode, "/chat/completions", chat("chat", content), "")
	}
	for i, instance := range []string{one, two, one} {
		if got := send(instance, "balanced", "halo"); got.status != 200 {
			t.Fatalf("request %d: %d %s", i+1, got.status, got.body)
		}
	}
	e.cloud.received()
	got := send(two, "balanced", "halo")
	seconds, _ := strconv.Atoi(got.header.Get("Retry-After"))
	if got.status != 429 || seconds < 1 || seconds > 60 || e.cloud.received() != "" {
		t.Errorf("%d, retry after %q, %s", got.status, got.header.Get("Retry-After"), got.body)
	}

	// Tokens: 320 characters are estimated at 80 of the 100 per minute.
	waitForFreshMinute()
	long := strings.Repeat("kata kata ", 32)
	// A provider that fails uses no tokens, so retries do not use up the limit.
	e.cloud.failWith(500)
	for i := range 3 {
		if got := send(one, "monitor", long); got.status != 502 {
			t.Fatalf("failed request %d: %d %s", i+1, got.status, got.body)
		}
	}
	e.cloud.failWith(0)
	if got := send(one, "monitor", long); got.status != 200 {
		t.Fatalf("%d %s", got.status, got.body)
	}
	// The estimate was replaced by the 10 tokens the provider counted.
	if got := send(two, "monitor", long); got.status != 200 {
		t.Fatalf("after correction: %d %s", got.status, got.body)
	}
	huge := long + long
	got = send(one, "monitor", huge)
	if got.status != 429 || got.header.Get("Retry-After") == "" {
		t.Errorf("over the token limit: %d %s", got.status, got.body)
	}

	e.flush()
	var limitedEvents int
	if err := e.database.Pool.QueryRow(ctx, `select count(*) from audit_events where decision = 'rate_limited' and status_code = 429`).Scan(&limitedEvents); err != nil || limitedEvents != 2 {
		t.Errorf("%d rate limited events, %v", limitedEvents, err)
	}
}

// waitForFreshMinute keeps token counting away from the end of a minute.
func waitForFreshMinute() {
	if now := time.Now(); now.Second() > 50 {
		time.Sleep(time.Until(now.Truncate(time.Minute).Add(time.Minute)))
	}
}

// Without Redis requests go through, quickly, and the audit event says so.
func TestLimitsFailOpen(t *testing.T) {
	// A Redis that accepts connections and never answers.
	hanging, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hanging.Close() })
	go func() {
		for {
			if _, err := hanging.Accept(); err != nil {
				return
			}
		}
	}()
	e := privacySetup(t, config.NER{})
	limited(t, e, "rpm_limit", "balanced", 1)
	limited(t, e, "tpm_limit", "balanced", 1)
	for _, address := range []string{"127.0.0.1:1", hanging.Addr().String()} {
		e.url = e.serve(limiterFor(t, "redis://"+address, e))
		for range 3 {
			start := time.Now()
			got := e.post(t, "balanced", "/chat/completions", chat("chat", "halo semua"), "")
			if got.status != 200 || time.Since(start) > 3*time.Second {
				t.Fatalf("%s: %d after %v %s", address, got.status, time.Since(start), got.body)
			}
		}
	}
	e.flush()
	var warned int
	if err := e.database.Pool.QueryRow(context.Background(), `select count(*) from audit_events where 'ratelimit_unavailable' = any(warnings)`).Scan(&warned); err != nil || warned != 6 {
		t.Errorf("%d events with the warning, %v", warned, err)
	}
	var alerts int
	eventually := time.Now().Add(5 * time.Second)
	for alerts == 0 && time.Now().Before(eventually) {
		if err := e.database.Pool.QueryRow(context.Background(), `select count(*) from alerts where kind = 'redis_down' and resolved_at is null`).Scan(&alerts); err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if alerts != 1 {
		t.Errorf("%d open alerts", alerts)
	}
}
