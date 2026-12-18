package server

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
	"github.com/egiwibowo13/weir/internal/platform/telemetry"
	"github.com/egiwibowo13/weir/internal/web"
)

const (
	shutdownTimeout = 20 * time.Second
	adminTimeout    = 30 * time.Second
	probeTimeout    = 2 * time.Second
	databaseWait    = 30 * time.Second
)

// Options changes what Run serves.
type Options struct {
	// PrivacyOnly serves the standalone privacy API instead of the chat data
	// plane.
	PrivacyOnly bool
}

// Run starts both listeners and blocks until ctx ends, then shuts down.
func Run(ctx context.Context, cfg *config.Config, logOutput io.Writer, opts Options) error {
	logger := telemetry.NewLogger(logOutput, cfg.Env.LogLevel)
	cache.SetLogger(logger)
	registry := telemetry.NewRegistry()

	database, err := db.Open(ctx, cfg.Env.DatabaseURL.Reveal())
	if err != nil {
		return err
	}
	defer database.Close()
	if err := migrate(ctx, logger, database, databaseWait); err != nil {
		return err
	}

	redis, err := cache.Open(cfg.Env.RedisURL.Reveal(), registry)
	if err != nil {
		return err
	}
	defer func() { _ = redis.Close() }()

	key, err := base64.StdEncoding.DecodeString(cfg.Env.MasterKey.Reveal())
	if err != nil {
		return errors.New("server: master key is not base64")
	}
	cipher, err := crypto.NewCipher(key)
	if err != nil {
		return err
	}

	// Tracing is on only with OTEL_EXPORTER_OTLP_ENDPOINT. A failure leaves the
	// gateway running without spans. The error is not logged, as it may name the endpoint.
	tracer, stopTracing, err := telemetry.SetupTracing(ctx)
	switch {
	case err != nil:
		logger.Warn("tracing setup failed, spans are off")
		tracer = nil
	case os.Getenv(telemetry.EndpointEnv) != "":
		logger.Info("tracing enabled")
		defer func() {
			flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
			defer cancel()
			_ = stopTracing(flush)
		}()
	}

	app := Wire(Deps{
		DB: database, Cache: redis, Crypto: cipher, Clock: clock.System{}, Logger: logger, NER: cfg.Privacy.NER, Tracer: tracer,
		RetentionDays: cfg.Audit.RetentionDays, Registry: registry,
	})
	// Partitions exist before the first event. A failure is not fatal, as the
	// default partition takes what has no month.
	if err := app.PrepareAudit(ctx); err != nil {
		logger.Error("audit maintenance failed", slog.String("error", err.Error()))
	}
	// Usage stops after the audit trail, which waits for the requests that are
	// still running, so that they are counted.
	defer background(context.WithoutCancel(ctx), app.Usage)()
	// Deferred before the others, so that it stops after them and records what
	// they do.
	defer background(context.WithoutCancel(ctx), app.Audit)()
	if err := app.Settings.Sync(ctx, cfg); err != nil {
		return err
	}

	token, needed, err := app.Identity.StartSetup(ctx)
	if err != nil {
		return err
	}
	if needed {
		// The only credential ever logged, on purpose (plan Q22). It stops
		// working once the first admin exists.
		logger.Warn("no admin yet: open the dashboard and enter this setup token", slog.String("setup_token", token))
	}

	// Both stop before the Redis client and the database close.
	defer background(ctx, app.Apps.Listen)()
	defer background(ctx, app.Health)()
	defer background(ctx, app.Policies)()
	defer background(ctx, app.SettingsChanges)()

	var listenConfig net.ListenConfig
	dataListener, err := listenConfig.Listen(ctx, "tcp", cfg.Server.DataPlaneAddr)
	if err != nil {
		return fmt.Errorf("server: data plane: %w", err)
	}
	adminListener, err := listenConfig.Listen(ctx, "tcp", cfg.Server.AdminAddr)
	if err != nil {
		_ = dataListener.Close()
		return fmt.Errorf("server: admin: %w", err)
	}

	v1, privacyAPI := dataPlaneAPIs(opts.PrivacyOnly, cfg.Privacy.StandaloneAPI, app.Gateway.Routes, app.Privacy)

	logger.Info("weir started",
		slog.Bool("chat_api", v1 != nil), slog.Bool("privacy_api", privacyAPI != nil),
		slog.String("data_plane_addr", dataListener.Addr().String()),
		slog.String("admin_addr", adminListener.Addr().String()))
	defer logger.Info("weir stopped")

	return serve(ctx, shutdownTimeout,
		endpoint{newHTTPServer(dataPlaneRouter(logger, registry, database, redis, v1, privacyAPI), logger), dataListener},
		endpoint{newHTTPServer(adminRouter(logger, app.Admin), logger), adminListener},
	)
}

// dataPlaneAPIs picks what the public port serves. A nil API is left out.
func dataPlaneAPIs(privacyOnly, standalone bool, chat, privacyAPI func(chi.Router)) (v1, standaloneAPI func(chi.Router)) {
	switch {
	case privacyOnly:
		return nil, privacyAPI
	case standalone:
		return chat, privacyAPI
	}
	return chat, nil
}

// background runs a loop and returns a function that stops it and waits.
func background(ctx context.Context, loop func(context.Context)) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		loop(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

// migrate brings the schema up to date before serving. It first waits for
// Postgres, which may start at the same time as Weir. Instances that start
// together are serialized by the migration lock.
func migrate(ctx context.Context, logger *slog.Logger, database *db.DB, wait time.Duration) error {
	waitCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		err := database.Ping(waitCtx)
		if err == nil {
			break
		}
		select {
		case <-waitCtx.Done():
			return fmt.Errorf("server: database unreachable: %w", err)
		case <-time.After(500 * time.Millisecond):
		}
	}
	applied, err := database.MigrateUp(ctx)
	if err != nil {
		return err
	}
	logger.Info("database migrated", slog.Int("applied", applied))
	return nil
}

// pinger is a dependency that /readyz checks.
type pinger interface {
	Ping(ctx context.Context) error
}

// dataPlaneRouter serves the public port. It has no blanket timeout because
// model responses stream for as long as the route allows. A nil API is left
// out.
func dataPlaneRouter(logger *slog.Logger, registry *prometheus.Registry, database, redis pinger, v1, privacyAPI func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.Log(logger), httpx.Recover(logger, apierror.WriteOpenAI))
	r.Group(func(r chi.Router) {
		r.Use(httpx.Timeout(probeTimeout))
		r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
			httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
		})
		r.Get("/readyz", readyz(database, redis))
		r.Method(http.MethodGet, "/metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	})
	if v1 != nil {
		r.Route("/v1", v1)
	}
	if privacyAPI != nil {
		r.Route("/privacy/v1", privacyAPI)
	}
	return r
}

// readyz fails only without Postgres. A Redis outage is reported but keeps the
// instance in the load balancer (plan 8.7).
func readyz(database, redis pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		redisErr := make(chan error, 1)
		go func() { redisErr <- redis.Ping(r.Context()) }()

		status, body := http.StatusOK, map[string]string{"database": "up", "redis": "up"}
		if database.Ping(r.Context()) != nil {
			status, body["database"] = http.StatusServiceUnavailable, "down"
		}
		if <-redisErr != nil {
			body["redis"] = "down"
		}
		httpx.JSON(w, status, body)
	}
}

func adminRouter(logger *slog.Logger, admin http.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.Log(logger), httpx.Recover(logger, apierror.WriteAdmin), httpx.Timeout(adminTimeout))
	// The dashboard shares the port with its API.
	r.Mount("/", web.Handler(admin))
	return r
}

func newHTTPServer(handler http.Handler, logger *slog.Logger) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		IdleTimeout:       120 * time.Second,
		// No WriteTimeout: it would cut long streams.
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
}

type endpoint struct {
	server   *http.Server
	listener net.Listener
}

// serve runs the endpoints until ctx ends or one of them fails. In flight
// requests get up to grace to finish.
func serve(ctx context.Context, grace time.Duration, endpoints ...endpoint) error {
	failed := make(chan error, len(endpoints))
	for _, e := range endpoints {
		go func() {
			if err := e.server.Serve(e.listener); !errors.Is(err, http.ErrServerClosed) {
				failed <- fmt.Errorf("server: serve: %w", err)
			}
		}()
	}

	var result error
	select {
	case <-ctx.Done():
	case result = <-failed:
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()
	stopped := make(chan error, len(endpoints))
	for _, e := range endpoints {
		go func() {
			err := e.server.Shutdown(shutdownCtx)
			if err != nil {
				_ = e.server.Close()
				err = fmt.Errorf("server: shutdown: %w", err)
			}
			stopped <- err
		}()
	}
	for range endpoints {
		result = errors.Join(result, <-stopped)
	}
	return result
}
