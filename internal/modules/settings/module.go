package settings

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/platform/cache"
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
	Cache   *cache.Client // optional, tells the other instances of a change
	Logger  *slog.Logger  // optional
}

// Module is the settings module.
type Module struct {
	deps Deps
	svc  *service
}

// New builds the module.
func New(deps Deps) *Module {
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	return &Module{deps: deps, svc: &service{deps: deps, instance: uuid.NewString()}}
}

// Service returns the module service.
func (m *Module) Service() Service {
	return m.svc
}

// OnChange registers fn to run after a setting changed, on this instance and on
// the others. Call it before serving. fn reads the new values from Service.
func (m *Module) OnChange(fn func(context.Context)) { m.svc.onChange(fn) }

// Listen runs the hooks when another instance changes a setting, until ctx ends.
func (m *Module) Listen(ctx context.Context) { m.svc.listen(ctx) }

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) { m.svc.routes(r) }
