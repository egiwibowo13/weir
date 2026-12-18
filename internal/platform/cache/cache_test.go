package cache_test

import (
	"context"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/egiwibowo13/weir/internal/platform/cache"
)

// proxy keeps one stable address for the client, because Docker gives a
// restarted container a new host port.
func proxy(t *testing.T, backend *atomic.Value) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			in, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = in.Close() }()
				out, err := net.Dial("tcp", backend.Load().(string))
				if err != nil {
					return
				}
				go func() {
					_, _ = io.Copy(out, in)
					_ = out.Close()
				}()
				_, _ = io.Copy(in, out)
			}()
		}
	}()
	return listener.Addr().String()
}

func endpoint(t *testing.T, c *redis.RedisContainer) string {
	t.Helper()
	url, err := c.ConnectionString(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(url, "redis://")
}

// publishUntilReceived retries, since a publish before the subscription is
// active reaches nobody.
func publishUntilReceived(t *testing.T, client *cache.Client, events <-chan cache.Event, want cache.Event) {
	t.Helper()
	deadline := time.After(30 * time.Second)
	for {
		_ = client.Publish(context.Background(), want)
		select {
		case got := <-events:
			if got == want {
				return
			}
		case <-time.After(100 * time.Millisecond):
		case <-deadline:
			t.Fatalf("event %+v not received", want)
		}
	}
}

func TestPubSubSurvivesRestart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	container, err := redis.Run(ctx, "redis:7-alpine")
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	var backend atomic.Value
	backend.Store(endpoint(t, container))

	registry := prometheus.NewRegistry()
	client, err := cache.Open("redis://"+proxy(t, &backend), registry)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()

	events := make(chan cache.Event, 1000)
	done := make(chan struct{})
	go func() {
		defer close(done)
		client.Listen(ctx, func(e cache.Event) { events <- e })
	}()

	publishUntilReceived(t, client, events, cache.Event{Type: cache.EventKeyRevoked, ID: "first"})

	timeout := 5 * time.Second
	if err := container.Stop(ctx, &timeout); err != nil {
		t.Fatal(err)
	}
	if err := client.Ping(ctx); err == nil {
		t.Error("ping succeeded while Redis is stopped")
	}
	count, err := testutil.GatherAndCount(registry, "weir_redis_errors_total")
	if err != nil || count != 1 {
		t.Fatalf("metric not registered: %d, %v", count, err)
	}
	families, err := registry.Gather()
	if err != nil || families[0].GetMetric()[0].GetCounter().GetValue() < 1 {
		t.Errorf("errors not counted: %v", err)
	}

	if err := container.Start(ctx); err != nil {
		t.Fatal(err)
	}
	backend.Store(endpoint(t, container))
	publishUntilReceived(t, client, events, cache.Event{Type: cache.EventPolicyPublished, Version: 7})

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("Listen did not stop")
	}
}

func TestKey(t *testing.T) {
	if got := cache.Key("rl", "key", "abc"); got != "weir:rl:key:abc" {
		t.Errorf("got %q", got)
	}
}

func TestOpenErrors(t *testing.T) {
	_, err := cache.Open("redis://user:s3cret@host:notaport", prometheus.NewRegistry())
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("err = %v", err)
	}
	registry := prometheus.NewRegistry()
	if _, err := cache.Open("redis://localhost:6379", registry); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Open("redis://localhost:6379", registry); err == nil {
		t.Error("duplicate metric registration accepted")
	}
}
