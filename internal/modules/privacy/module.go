package privacy

import (
	"log/slog"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/weirhq/weir/internal/modules/audit"
	"github.com/weirhq/weir/internal/modules/privacy/detectors"
	"github.com/weirhq/weir/internal/platform/clock"
	"github.com/weirhq/weir/internal/platform/config"
	"github.com/weirhq/weir/internal/platform/db"
)

// Deps holds everything the module needs.
type Deps struct {
	DB     *db.DB
	Clock  clock.Clock
	Audit  audit.Writer
	NER    config.NER
	Logger *slog.Logger // optional
}

// Module is the privacy module.
type Module struct {
	deps Deps
	svc  service
}

// New builds the module.
func New(deps Deps) *Module {
	url := ""
	if deps.NER.Enabled {
		url = deps.NER.URL
	}
	active := StandardDetectors(url, time.Duration(deps.NER.TimeoutMS)*time.Millisecond)
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	classes := &classifier{store: dbStore{deps.DB}, clock: deps.Clock}
	return &Module{deps: deps, svc: service{Engine: limit(NewEngine(active, defaultTimeout)), classifier: classes}}
}

// builtin lists the detectors that ship with Weir.
func builtin() []Detector {
	return slices.Concat(detectors.Global(), detectors.Indonesia(), detectors.Secrets(), detectors.Dictionaries())
}

// Service returns the module service.
func (m *Module) Service() Service {
	return m.svc
}

// StandaloneRoutes registers the standalone privacy API, relative to
// /privacy/v1. The caller puts API key authentication in front of it, and
// secret returns the token secret of the application it found.
func (m *Module) StandaloneRoutes(r chi.Router, secret TokenSecretFunc) {
	api{svc: m.svc, logger: m.deps.Logger, secret: secret}.routes(r)
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {}
