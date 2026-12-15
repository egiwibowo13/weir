package privacy

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/weirhq/weir/internal/modules/privacy/detectors"
	"github.com/weirhq/weir/internal/platform/clock"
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

	mu      sync.Mutex
	active  []Detector // never changed once set
	loaded  bool
	expires time.Time
}

// Scan implements Engine.
func (p *packed) Scan(ctx context.Context, texts []string) (ScanResult, error) {
	return NewEngine(p.detectors(ctx), p.timeout).Scan(ctx, texts)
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
