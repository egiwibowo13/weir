package policy

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/policy/dbgen"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/modules/reporting"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB      *db.DB
	Cache   *cache.Client
	Clock   clock.Clock
	Audit   audit.Writer
	Catalog catalog.Service
	Privacy privacy.Service
	// Apps is set with UseApps, as the apps module needs the settings module,
	// which needs this one.
	Apps apps.Service
	// Traffic gives the shape of the requests of the last 24 hours.
	Traffic reporting.Service
	Logger  *slog.Logger // optional
}

// Module is the policy module.
type Module struct {
	deps Deps
	svc  *service
}

// New builds the module.
func New(deps Deps) *Module {
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	policies := &store{load: func(ctx context.Context) ([]dbgen.ListActivePoliciesRow, error) {
		return dbgen.New(deps.DB.Pool).ListActivePolicies(ctx)
	}}
	return &Module{deps: deps, svc: &service{deps: deps, store: policies}}
}

// UseApps tells the module where applications are read, before any request.
func (m *Module) UseApps(a apps.Service) { m.svc.deps.Apps = a }

// Service returns the module service.
func (m *Module) Service() Service {
	return m.svc
}

// Listen reloads published policies until ctx ends.
func (m *Module) Listen(ctx context.Context) {
	m.svc.store.listen(ctx, m.deps.Cache, func(err error) {
		m.deps.Logger.WarnContext(ctx, "policy reload failed", slog.String("error", err.Error()))
	})
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) { m.svc.routes(r) }
