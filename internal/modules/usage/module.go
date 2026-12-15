package usage

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"

	"github.com/weirhq/weir/internal/modules/apps"
	"github.com/weirhq/weir/internal/modules/audit"
	"github.com/weirhq/weir/internal/platform/cache"
	"github.com/weirhq/weir/internal/platform/clock"
	"github.com/weirhq/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB     *db.DB
	Cache  *cache.Client
	Clock  clock.Clock
	Audit  audit.Writer
	Apps   apps.Service
	Logger *slog.Logger
}

// Module is the usage module.
type Module struct {
	deps     Deps
	limiter  *limiter
	recorder *recorder
}

// New builds the module.
func New(deps Deps) *Module {
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	if deps.Clock == nil {
		deps.Clock = clock.System{}
	}
	return &Module{deps: deps, limiter: newLimiter(deps), recorder: newRecorder(deps)}
}

// Limiter returns the rate limiter.
func (m *Module) Limiter() Limiter {
	return m.limiter
}

// Recorder returns the usage recorder. What it is given is kept in memory until
// Run writes it.
func (m *Module) Recorder() Recorder {
	return m.recorder
}

// Run writes the usage every 10 seconds until ctx ends, and what is left before
// it returns.
func (m *Module) Run(ctx context.Context) {
	m.recorder.run(ctx)
}

// Service returns the module service.
func (m *Module) Service() Service {
	return service{deps: m.deps}
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {}
