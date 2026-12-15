package reporting

import (
	"log/slog"

	"github.com/go-chi/chi/v5"

	"github.com/weirhq/weir/internal/modules/privacy"
	"github.com/weirhq/weir/internal/platform/clock"
	"github.com/weirhq/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB    *db.DB
	Clock clock.Clock
	// Classifier tells the data class of a detected type.
	Classifier privacy.Classifier
	Logger     *slog.Logger // nil drops the messages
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

// Service returns the module service.
func (m *Module) Service() Service {
	return service{deps: m.deps}
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {
	r.Get("/overview", m.overview)
}
