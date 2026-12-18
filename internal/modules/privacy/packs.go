package privacy

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/egiwibowo13/weir/internal/modules/privacy/detectors"
	"github.com/egiwibowo13/weir/internal/platform/clock"
)

// packTTL is how long the chosen detector packs are kept in memory, and so how
// long a change takes to apply.
const packTTL = 5 * time.Second

// packed scans with the detectors of the chosen packs only.
type packed struct {
	all     []Detector
	timeout time.Duration
	clock   clock.Clock
	logger  *slog.Logger
	source  PackSource // set before serving; nil runs every detector
	// admin returns what the admin turned off or added. Nil changes nothing.
	admin func(context.Context) (*snapshot, error)

	mu      sync.Mutex
	active  []Detector // never changed once set
	loaded  bool
	expires time.Time
}

// Scan implements Engine.
func (p *packed) Scan(ctx context.Context, texts []string) (ScanResult, error) {
	return NewEngine(p.withAdmin(ctx, p.detectors(ctx)), p.timeout).Scan(ctx, texts)
}

// withAdmin leaves out the detectors an admin turned off and adds the custom
// ones. When the settings were never read, the detectors stay as they are: the
// classification fails in that case, so nothing goes through unchecked.
func (p *packed) withAdmin(ctx context.Context, active []Detector) []Detector {
	if p.admin == nil {
		return active
	}
	snap, err := p.admin(ctx)
	if err != nil {
		p.logger.WarnContext(ctx, "detector settings could not be read", slog.String("error", err.Error()))
		return active
	}
	if len(snap.off) == 0 && len(snap.custom) == 0 {
		return active
	}
	out := make([]Detector, 0, len(active)+len(snap.custom))
	for _, d := range active {
		switch {
		case snap.off[d.ID()]:
			// the detector of a type that is off
		case len(snap.off) > 0 && d.ID() == "NER":
			out = append(out, gate(d, snap.off))
		default:
			out = append(out, d)
		}
	}
	return append(out, snap.custom...)
}

// detectors returns what a scan runs. Once the packs are read, one request at a
// time refreshes them while the others go on with what is there, and they stay
// in use when they cannot be read. Before that every detector runs, as finding
// too much is the safe side.
func (p *packed) detectors(ctx context.Context) []Detector {
	if p.source == nil {
		return p.all
	}
	now := p.clock.Now()
	p.mu.Lock()
	active, loaded := p.active, p.loaded
	if loaded {
		if now.Before(p.expires) {
			p.mu.Unlock()
			return active
		}
		p.expires = now.Add(packTTL) // claims the refresh, also if it fails
	}
	p.mu.Unlock()

	// A refresh serves all requests, so it does not end with the one that
	// happens to run it.
	readCtx := ctx
	if loaded {
		readCtx = context.WithoutCancel(ctx)
	}
	readCtx, cancel := context.WithTimeout(readCtx, readTimeout)
	defer cancel()
	chosen, err := p.source.DetectorPacks(readCtx)
	if err != nil {
		p.logger.WarnContext(ctx, "detector packs could not be read", slog.String("error", err.Error()))
		if loaded {
			return active
		}
		return p.all
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.active, p.loaded, p.expires = inPacks(p.all, chosen), true, now.Add(packTTL)
	return p.active
}

// inPacks drops the detectors of the packs that were not chosen. Only the global
// and indonesia packs can be left out: secret detection is always on, and the
// NER service has its own switch. A nil choice keeps everything.
func inPacks(all []Detector, chosen []string) []Detector {
	if chosen == nil {
		return all
	}
	return slices.DeleteFunc(slices.Clone(all), func(d Detector) bool {
		switch pack := d.Pack(); pack {
		case detectors.PackGlobal, detectors.PackIndonesia:
			return !slices.Contains(chosen, pack)
		}
		return false
	})
}
