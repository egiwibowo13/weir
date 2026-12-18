package audit

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// maintenanceInterval is how often partitions and retention are looked after.
// A failed run, such as a lock timeout, is tried again sooner.
const (
	maintenanceInterval = time.Hour
	maintenanceRetry    = time.Minute
)

// Deps holds everything the module needs.
type Deps struct {
	DB    *db.DB
	Clock clock.Clock
	// RetentionDays deletes older months. Zero keeps everything.
	RetentionDays int
	Logger        *slog.Logger
	Registry      prometheus.Registerer // may be nil
}

// Module is the audit module.
type Module struct {
	deps   Deps
	logger *slog.Logger
	writer *writer
	svc    service
	names  Directory // may be nil, events then carry no names
	// retention gives the days to keep, read at each maintenance run.
	retention RetentionSource
}

// New builds the module. Events are queued until Run writes them.
func New(deps Deps) *Module {
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	if deps.Clock == nil {
		deps.Clock = clock.System{}
	}
	w := newWriter(dbStore{deps.DB}, deps.Clock, deps.Logger, deps.Registry, queueSize)
	return &Module{deps: deps, logger: deps.Logger, writer: w, svc: service{
		writer:   w,
		verifier: func(ctx context.Context) (VerifyResult, error) { return verify(ctx, deps.DB) },
	}}
}

// Service returns the module service.
func (m *Module) Service() Service {
	return m.svc
}

// Writer returns the audit event writer.
func (m *Module) Writer() Writer {
	return m.writer
}

// UseDirectory sets who names the applications, models and admins that events
// refer to. It is set after New, as those modules need audit to be built first.
func (m *Module) UseDirectory(d Directory) {
	m.names = d
}

// UseRetention sets where the retention is read at each maintenance run, so that
// a change applies without a restart. Call it before Run. Without it, or when
// the read fails, Deps.RetentionDays applies.
func (m *Module) UseRetention(source RetentionSource) {
	m.retention = source
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {
	r.Get("/events", m.listEvents)
	r.Get("/events/export.csv", m.exportEvents)
	r.Get("/events/{id}", m.getEvent)
	r.Post("/events/verify", m.verifyEvents)
}

// Maintain creates the monthly partitions that are due and applies retention.
func (m *Module) Maintain(ctx context.Context) error {
	days := m.deps.RetentionDays
	if m.retention != nil {
		current, err := m.retention.RetentionDays(ctx)
		if err != nil {
			m.logger.WarnContext(ctx, "retention could not be read, using the value at start")
		} else {
			days = current
		}
	}
	return maintain(ctx, m.deps.DB, m.deps.Clock.Now(), days)
}

// Flush writes what is queued, for a command that does one thing and ends.
func (m *Module) Flush(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	m.writer.run(ctx)
}

// Run writes the events and looks after the partitions until ctx ends. Events
// still queued then are written before it returns.
func (m *Module) Run(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-timer.C:
			case <-ctx.Done():
				return
			}
			wait := maintenanceInterval
			if err := m.Maintain(ctx); err != nil && ctx.Err() == nil {
				m.logger.Error("audit maintenance failed", slog.String("error", err.Error()))
				wait = maintenanceRetry
			}
			timer.Reset(wait)
		}
	}()
	m.writer.run(ctx)
	<-done
}
