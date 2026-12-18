package identity

import (
	"log/slog"
	"sync"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// Deps holds everything the module needs. Cache and Audit are optional, so the
// command line can manage admins with only a database.
type Deps struct {
	DB     *db.DB
	Cache  *cache.Client
	Crypto *crypto.Cipher
	Clock  clock.Clock
	Audit  audit.Writer
	Logger *slog.Logger
	// BaseURL is where the dashboard is reached, such as https://weir.example.com.
	// Invite links start with it. When empty, the origin of the request is used.
	BaseURL string
}

// Module is the identity module.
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
		deps:     deps,
		throttle: newThrottle(deps.Cache, deps.Clock),
		hashing:  make(chan struct{}, maxConcurrentHashes),
		dummyHash: sync.OnceValue(func() string {
			return crypto.HashPassword("no admin has this password")
		}),
	}}
}

// Service returns the module service.
func (m *Module) Service() Service {
	return m.svc
}

// PublicRoutes registers the routes that work without a session.
func (m *Module) PublicRoutes(r chi.Router) {
	r.Get("/setup/status", m.svc.handleSetupStatus)
	r.Post("/setup", m.svc.handleSetup)
	r.Post("/auth/login", m.svc.handleLogin)
	r.Post("/admins/invites/{token}/accept", m.svc.handleAcceptInvite)
}

// Routes registers the routes behind RequireAdmin.
func (m *Module) Routes(r chi.Router) {
	r.Post("/auth/logout", m.svc.handleLogout)
	r.Get("/auth/me", m.svc.handleMe)
	r.Get("/admins", m.svc.handleListAdmins)
	r.Post("/admins/invites", m.svc.handleInvite)
	r.Delete("/admins/invites/{id}", m.svc.handleCancelInvite)
	r.Delete("/admins/{id}", m.svc.handleRemoveAdmin)
}
