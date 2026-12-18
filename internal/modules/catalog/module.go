package catalog

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB     *db.DB
	Cache  *cache.Client
	Crypto *crypto.Cipher
	Clock  clock.Clock
	Audit  audit.Writer
	Logger *slog.Logger // nil discards
}

// Module is the catalog module.
type Module struct {
	svc *service
}

// New builds the module.
func New(deps Deps) *Module {
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	if deps.Clock == nil {
		deps.Clock = clock.System{}
	}
	return &Module{svc: &service{deps: deps, client: providers.NewHTTPClient(), wait: sleep}}
}

// Service returns the module service.
func (m *Module) Service() Service {
	return m.svc
}

// Monitor returns the provider health check loop, which runs until its context
// ends. It is separate from Deps because alerts belong to a module that is
// built after this one.
func (m *Module) Monitor(alerts Alerts) func(context.Context) {
	m.svc.alerts = alerts
	return newMonitor(m.svc, alerts).run
}

// UseApplications connects the apps module, which is built after this one.
func (m *Module) UseApplications(apps Applications) {
	m.svc.apps = apps
}

// UseTraffic connects the reporting module, which is built after this one.
func (m *Module) UseTraffic(traffic Traffic) {
	m.svc.traffic = traffic
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {
	m.svc.routes(r)
}
