package usage

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB    *db.DB
	Cache *cache.Client
	Clock clock.Clock
	Audit audit.Writer
	Apps  apps.Service
	// Zoner gives the timezone in which budgets reset. Without it they reset in UTC.
	Zoner  Zoner
	Logger *slog.Logger
}

// Module is the usage module.
type Module struct {
	deps     Deps
	limiter  *limiter
	recorder *recorder
	budgets  *budgetEngine
}

// New builds the module.
func New(deps Deps) *Module {
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	if deps.Clock == nil {
		deps.Clock = clock.System{}
	}
	m := &Module{deps: deps, limiter: newLimiter(deps)}
	m.budgets = newBudgetEngine(deps, m.limiter)
	m.recorder = newRecorder(deps, m.budgets)
	return m
}

// Budgets returns the check of budgets that the gateway makes before a request
// is sent.
func (m *Module) Budgets() Budgets {
	return m.budgets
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
	return service{deps: m.deps, engine: m.budgets}
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {
	r.Get("/budgets", m.listBudgets)
	r.Put("/budgets/{scope}/{scope_id}", m.setBudget)
	r.Delete("/budgets/{scope}/{scope_id}", m.deleteBudget)
	r.Get("/alerts", m.listAlerts)
	r.Post("/alerts/{id}/resolve", m.resolveAlert)
}
