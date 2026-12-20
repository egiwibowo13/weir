package apps

import (
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB       *db.DB
	Cache    *cache.Client
	Crypto   *crypto.Cipher
	Clock    clock.Clock
	Audit    audit.Writer
	Identity identity.Service
	Projects Projects
	Logger   *slog.Logger
}

// Module is the apps module.
type Module struct {
	svc *service
}

// New builds the module.
func New(deps Deps) *Module {
	if deps.Clock == nil {
		deps.Clock = clock.System{}
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	return &Module{svc: &service{
		deps:    deps,
		entries: map[[32]byte]entry{},
		touched: map[[16]byte]time.Time{},
	}}
}

// UseCleaner connects the owner of what an application sets up, which is built
// after this module. It is told when the admin API deletes an application.
func (m *Module) UseCleaner(c Cleaner) {
	m.svc.cleaner = c
}

// Service returns the module service.
func (m *Module) Service() Service {
	return m.svc
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {
	r.Get("/applications", m.svc.handleListApplications)
	r.Post("/applications", m.svc.handleCreateApplication)
	r.Get("/applications/{id}", m.svc.handleGetApplication)
	r.Patch("/applications/{id}", m.svc.handleUpdateApplication)
	r.Delete("/applications/{id}", m.svc.handleDeleteApplication)
	r.Get("/applications/{id}/keys", m.svc.handleListKeys)
	r.Post("/applications/{id}/keys", m.svc.handleCreateKey)
	r.Get("/applications/{id}/models", m.svc.handleListModels)
	r.Put("/applications/{id}/models/{modelId}", m.svc.handleAddModel)
	r.Delete("/applications/{id}/models/{modelId}", m.svc.handleRemoveModel)
	r.Post("/keys/{id}/revoke", m.svc.handleRevokeKey)
}
