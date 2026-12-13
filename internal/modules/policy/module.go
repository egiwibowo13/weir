package policy

import (
	"github.com/go-chi/chi/v5"

	"github.com/weirhq/weir/internal/modules/audit"
	"github.com/weirhq/weir/internal/modules/catalog"
	"github.com/weirhq/weir/internal/modules/privacy"
	"github.com/weirhq/weir/internal/platform/cache"
	"github.com/weirhq/weir/internal/platform/clock"
	"github.com/weirhq/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB      *db.DB
	Cache   *cache.Client
	Clock   clock.Clock
	Audit   audit.Writer
	Catalog catalog.Service
	Privacy privacy.Service
}

// Module is the policy module.
type Module struct {
	deps Deps
}

// New builds the module.
func New(deps Deps) *Module {
	return &Module{deps: deps}
}

// Service returns the module service.
func (m *Module) Service() Service {
	return service{deps: m.deps}
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {}
