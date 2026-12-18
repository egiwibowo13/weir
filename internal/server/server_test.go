package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
	"github.com/egiwibowo13/weir/internal/platform/telemetry"
)

var discard = slog.New(slog.DiscardHandler)

func noRoutes(chi.Router) {}

func get(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func TestDataPlane(t *testing.T) {
	ctx := context.Background()
	up := dbtest.Start(t)
	down, err := db.Open(ctx, "postgres://weir:weir@127.0.0.1:1/weir?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(down.Close)

	registry := telemetry.NewRegistry()
	noRedis, err := cache.Open("redis://127.0.0.1:1", registry)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = noRedis.Close() })

	tests := []struct {
		name            string
		database, redis pinger
		code            int
		body            string
	}{
		{"all up", up, up, 200, `{"database":"up","redis":"up"}`},
		{"redis down", up, noRedis, 200, `{"database":"up","redis":"down"}`},
		{"database down", down, up, 503, `{"database":"down","redis":"up"}`},
		{"all down", down, noRedis, 503, `{"database":"down","redis":"down"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := dataPlaneRouter(discard, registry, tt.database, tt.redis, noRoutes, nil)
			if code, body := get(t, h, "/readyz"); code != tt.code || body != tt.body {
				t.Errorf("got %d %s", code, body)
			}
			if code, _ := get(t, h, "/healthz"); code != 200 {
				t.Errorf("healthz %d", code)
			}
		})
	}

	h := dataPlaneRouter(discard, registry, up, noRedis, noRoutes, nil)
	if code, body := get(t, h, "/metrics"); code != 200 || !strings.Contains(body, "weir_redis_errors_total") {
		t.Errorf("metrics: %d", code)
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestServeGracefulShutdown(t *testing.T) {
	for _, tt := range []struct {
		name     string
		grace    time.Duration
		finishes bool
	}{
		{"waits for in flight requests", 5 * time.Second, true},
		{"gives up after the grace period", 50 * time.Millisecond, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			started, release := make(chan struct{}), make(chan struct{})
			handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				close(started)
				<-release
				_, _ = io.WriteString(w, "done")
			})
			l := listen(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			result := make(chan error, 1)
			go func() { result <- serve(ctx, tt.grace, endpoint{newHTTPServer(handler, discard), l}) }()

			response := make(chan error, 1)
			go func() {
				res, err := http.Get("http://" + l.Addr().String())
				if err == nil {
					_, err = io.ReadAll(res.Body)
					_ = res.Body.Close()
				}
				response <- err
			}()
			<-started
			cancel()
			if tt.finishes {
				time.Sleep(100 * time.Millisecond)
				close(release)
				if err := <-result; err != nil {
					t.Errorf("serve: %v", err)
				}
				if err := <-response; err != nil {
					t.Errorf("request cut: %v", err)
				}
				return
			}
			defer close(release)
			if err := <-result; !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("serve: %v", err)
			}
		})
	}
}

func TestMigrateOnStart(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	for range 2 {
		if err := migrate(ctx, discard, database, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	statuses, err := database.MigrationStatus(ctx)
	if err != nil || len(statuses) == 0 || !statuses[0].Applied {
		t.Fatalf("status %+v, err %v", statuses, err)
	}

	down, err := db.Open(ctx, "postgres://weir:weir@127.0.0.1:1/weir?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(down.Close)
	if err := migrate(ctx, discard, down, time.Second); err == nil {
		t.Error("no error without a database")
	}
}
