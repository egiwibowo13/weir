package connect

import (
	"log/slog"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
)

// Deps holds everything the module needs.
type Deps struct {
	Catalog catalog.Service
	Apps    apps.Service
	Logger  *slog.Logger // nil discards
}

// Module is the connect module.
type Module struct {
	svc *service
}

// New builds the module.
func New(deps Deps) *Module {
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	return &Module{svc: &service{deps: deps}}
}

// Service returns the module service.
func (m *Module) Service() Service {
	return m.svc
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {
	r.Post("/connections", m.svc.handleConnect)
	r.Post("/applications/{id}/own-route", m.svc.handleOwnRoute)
	r.Post("/applications/{id}/own-provider", m.svc.handleOwnProvider)
	r.Get("/applications/{id}/setup", m.svc.handleSetup)
}
