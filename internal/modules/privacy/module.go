package privacy

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/privacy/detectors"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/db"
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
	deps  Deps
	svc   service
	packs *packed
	admin *admin
}

// New builds the module.
func New(deps Deps) *Module {
	var ner Detector
	if deps.NER.URL != "" {
		ner = detectors.NewNER(deps.NER.URL, time.Duration(deps.NER.TimeoutMS)*time.Millisecond)
	}
	if deps.Clock == nil {
		deps.Clock = clock.System{}
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	classes := &classifier{store: dbStore{deps.DB}, clock: deps.Clock}
	packs := &packed{all: builtin(), ner: ner, nerDefault: deps.NER.Enabled, timeout: defaultTimeout, clock: deps.Clock, logger: deps.Logger, admin: classes.load}
	return &Module{
		deps: deps, svc: service{Engine: limit(packs), classifier: classes}, packs: packs,
		admin: newAdmin(deps, dbStore{deps.DB}, classes),
	}
}

// UsePacks limits every scan to the detector packs of source. It is not part of
// Deps because the module that has them is built later. Call it before serving;
// without it every detector runs.
func (m *Module) UsePacks(source PackSource) {
	m.packs.source = source
	if n, ok := source.(NERSource); ok {
		m.packs.nerOn = n.NEREnabled
	}
}

// Reload applies a change of the packs or the NER switch at once, without a
// restart. It is safe while requests run.
func (m *Module) Reload(ctx context.Context) error {
	return m.packs.Reload(ctx)
}

// UseHits connects the module that counts detections, which is built after
// this one. Without it the detector list shows no hits.
func (m *Module) UseHits(hits HitSource) {
	m.admin.hits = hits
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
func (m *Module) Routes(r chi.Router) {
	m.admin.routes(r)
}
