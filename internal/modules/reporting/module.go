package reporting

import (
	"log/slog"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB    *db.DB
	Clock clock.Clock
	// Classifier tells the data class of a detected type.
	Classifier privacy.Classifier
	// Budgets gives the budget of each key. The usage report works without it.
	Budgets usage.Service
	Logger  *slog.Logger // nil drops the messages
}

// Module is the reporting module.
type Module struct {
	deps Deps
}

// New builds the module.
func New(deps Deps) *Module {
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	return &Module{deps: deps}
}

// UseBudgets lets the usage report show the budget of each key.
func (m *Module) UseBudgets(budgets usage.Service) {
	m.deps.Budgets = budgets
}

// Service returns the module service.
func (m *Module) Service() Service {
	return service{deps: m.deps}
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {
	r.Get("/overview", m.overview)
	r.Get("/usage", m.usageReport)
}
