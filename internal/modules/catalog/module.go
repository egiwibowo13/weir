package catalog

import (
	"github.com/go-chi/chi/v5"

	"github.com/weirhq/weir/internal/modules/audit"
	"github.com/weirhq/weir/internal/modules/catalog/providers"
	"github.com/weirhq/weir/internal/platform/cache"
	"github.com/weirhq/weir/internal/platform/clock"
	"github.com/weirhq/weir/internal/platform/crypto"
	"github.com/weirhq/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB     *db.DB
	Cache  *cache.Client
	Crypto *crypto.Cipher
	Clock  clock.Clock
	Audit  audit.Writer
}

// Module is the catalog module.
type Module struct {
	svc *service
}

// New builds the module.
func New(deps Deps) *Module {
	return &Module{svc: &service{deps: deps, client: providers.NewHTTPClient(), wait: sleep}}
}

// Service returns the module service.
func (m *Module) Service() Service {
	return m.svc
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {}
