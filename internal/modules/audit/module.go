package audit

import (
	"github.com/go-chi/chi/v5"

	"github.com/weirhq/weir/internal/platform/clock"
	"github.com/weirhq/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB    *db.DB
	Clock clock.Clock
}

// Module is the audit module.
type Module struct {
	deps Deps
}

// New builds the module.
func New(deps Deps) *Module {
	return &Module{deps: deps}
}

// Service returns the module service.
func (m *Module) Service() Service {
	return service{}
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {}

// Writer returns the audit event writer.
func (m *Module) Writer() Writer {
	return service{}
}
