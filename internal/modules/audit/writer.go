package audit

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/egiwibowo13/weir/internal/platform/clock"
)

// Limits of plan T25.
const (
	queueSize = 10_000
	batchSize = 500
	interval  = 200 * time.Millisecond
	fullWait  = 50 * time.Millisecond
	// writeTimeout bounds one batch, and drainTimeout all that is left at
	// shutdown.
	writeTimeout = 10 * time.Second
	drainTimeout = 15 * time.Second
)

// writer puts events in the chain from one goroutine.
type writer struct {
	store  store
	clock  clock.Clock
	logger *slog.Logger

	// space holds one value for every event queued or reserved, so that a
	// reserved event can always be queued.
	space chan struct{}
	queue chan pending
	// failing is set while the last batch could not be written.
	failing atomic.Bool

	dropped, failures, refused prometheus.Counter
}

func newWriter(s store, c clock.Clock, logger *slog.Logger, registry prometheus.Registerer, size int) *writer {
	w := &writer{
		store: s, clock: c, logger: logger,
		space: make(chan struct{}, size), queue: make(chan pending, size),
		dropped: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "weir_audit_dropped_events_total", Help: "Audit events lost because the queue was full or shutdown ran out of time.",
		}),
		failures: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "weir_audit_write_failures_total", Help: "Batches of audit events that could not be written and were tried again.",
		}),
		refused: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "weir_audit_refused_requests_total", Help: "Strict requests refused because the audit trail could not take their event.",
		}),
	}
	if registry != nil {
		registry.MustRegister(w.dropped, w.failures, w.refused)
	}
	return w
}

func (w *writer) Write(ev Event) {
	slot, _ := w.Reserve(context.Background(), false) // never fails when not strict
	slot.Write(ev)
}

func (w *writer) Reserve(ctx context.Context, strict bool) (Slot, error) {
	if strict && w.failing.Load() {
		w.refused.Inc()
		return nil, ErrUnavailable
	}
	select {
	case w.space <- struct{}{}:
		return &slot{w: w, held: true}, nil
	default:
	}
	if strict {
		w.refused.Inc()
		return nil, ErrUnavailable
	}
	timer := time.NewTimer(fullWait)
	defer timer.Stop()
	select {
	case w.space <- struct{}{}:
		return &slot{w: w, held: true}, nil
	case <-timer.C:
	case <-ctx.Done():
	}
	return &slot{w: w}, nil
}

type slot struct {
	w    *writer
	held bool // has a place in the queue
	once sync.Once
}

func (s *slot) Write(ev Event) {
	s.once.Do(func() {
		if !s.held {
			// There may be room again by now.
			select {
			case s.w.space <- struct{}{}:
				s.held = true
			default:
			}
		}
		if !s.held {
			s.w.dropped.Inc()
			s.w.logger.Warn("audit queue is full, an event was dropped")
			return
		}
		s.w.queue <- newPending(ev, s.w.clock.Now())
	})
}

func (s *slot) Release() {
	s.once.Do(func() {
		if s.held {
			<-s.w.space
		}
	})
}

// run writes queued events until ctx ends, then writes what is left.
func (w *writer) run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	batch := make([]pending, 0, batchSize)
	take := func(p pending) {
		<-w.space
		batch = append(batch, p)
	}
	flush := func(ctx context.Context) bool {
		if len(batch) == 0 {
			return true
		}
		ctx, cancel := context.WithTimeout(ctx, writeTimeout)
		defer cancel()
		if err := w.store.insert(ctx, batch); err != nil {
			// The batch is kept. Meanwhile the queue fills up, and Strict
			// requests are refused.
			w.failing.Store(true)
			w.failures.Inc()
			w.logger.Error("audit events could not be written", slog.Int("events", len(batch)), slog.String("error", err.Error()))
			return false
		}
		w.failing.Store(false)
		batch = batch[:0]
		return true
	}

	for {
		queue := w.queue
		if len(batch) >= batchSize {
			queue = nil // wait for the batch to be written
		}
		select {
		case p := <-queue:
			take(p)
			// A failing database is only tried at the ticker.
			if len(batch) >= batchSize && !w.failing.Load() {
				flush(context.WithoutCancel(ctx))
			}
		case <-ticker.C:
			flush(context.WithoutCancel(ctx))
		case <-ctx.Done():
			last, cancel := context.WithTimeout(context.WithoutCancel(ctx), drainTimeout)
			defer cancel()
			w.drain(last, &batch, take, flush)
			return
		}
	}
}

// drain writes what is queued, and waits for the events of requests that are
// still running, as they hold a place in the queue.
func (w *writer) drain(ctx context.Context, batch *[]pending, take func(pending), flush func(context.Context) bool) {
	lost := func() {
		n := len(*batch) + len(w.space) // queued and reserved
		w.dropped.Add(float64(n))
		w.logger.Error("audit events were lost at shutdown", slog.Int("events", n))
	}
	for {
		for len(*batch) < batchSize && len(w.queue) > 0 {
			take(<-w.queue)
		}
		switch {
		case len(*batch) > 0:
			if flush(ctx) {
				continue
			}
			// The database may come back in the time that is left. A batch
			// tried again is never stored twice.
			select {
			case <-time.After(interval):
			case <-ctx.Done():
				lost()
				return
			}
		case len(w.space) == 0:
			return
		default:
			select {
			case p := <-w.queue:
				take(p)
			case <-time.After(10 * time.Millisecond): // a place may be released
			case <-ctx.Done():
				lost()
				return
			}
		}
	}
}
