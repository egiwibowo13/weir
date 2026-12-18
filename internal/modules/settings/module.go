package settings

import (
	"log/slog"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB      *db.DB
	Clock   clock.Clock
	Audit   audit.Writer
	Catalog catalog.Service
	Policy  policy.Service
	Logger  *slog.Logger // optional
}

// Module is the settings module.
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

// Service returns the module service.
func (m *Module) Service() Service {
	return service{deps: m.deps}
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {}
