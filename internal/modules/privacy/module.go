package privacy

import (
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
	DB    *db.DB
	Clock clock.Clock
	Audit audit.Writer
	NER   config.NER
}

// Module is the privacy module.
type Module struct {
	deps Deps
	svc  service
}

// New builds the module.
func New(deps Deps) *Module {
	active := builtin()
	if deps.NER.Enabled {
		timeout := time.Duration(deps.NER.TimeoutMS) * time.Millisecond
		active = append(active, detectors.NewNER(deps.NER.URL, timeout))
	}
	classes := &classifier{store: dbStore{deps.DB}, clock: deps.Clock}
	return &Module{deps: deps, svc: service{Engine: NewEngine(active, defaultTimeout), classifier: classes}}
}

// builtin lists the detectors that ship with Weir.
func builtin() []Detector {
	return slices.Concat(detectors.Global(), detectors.Indonesia(), detectors.Secrets(), detectors.Dictionaries())
}

// Service returns the module service.
func (m *Module) Service() Service {
	return m.svc
}

// Routes registers the admin API routes of the module.
func (m *Module) Routes(r chi.Router) {}
