package apps

import (
	"github.com/go-chi/chi/v5"

	"github.com/weirhq/weir/internal/modules/audit"
	"github.com/weirhq/weir/internal/modules/identity"
	"github.com/weirhq/weir/internal/platform/cache"
	"github.com/weirhq/weir/internal/platform/clock"
	"github.com/weirhq/weir/internal/platform/crypto"
	"github.com/weirhq/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB       *db.DB
	Cache    *cache.Client
	Crypto   *crypto.Cipher
	Clock    clock.Clock
	Audit    audit.Writer
	Identity identity.Service
}

// Module is the apps module.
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
