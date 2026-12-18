package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/catalog/dbgen"
)

const (
	healthInterval = 30 * time.Second
	healthTimeout  = 10 * time.Second
	healthSlow     = 2 * time.Second
	downAfter      = 3 // failures in a row
	alertDown      = "provider_down"
)

// monitor checks every provider on an interval. Failure counts live in memory,
// so after a restart it takes three new failures to mark a provider down.
type monitor struct {
	svc                     *service
	alerts                  Alerts
	interval, timeout, slow time.Duration

	mu       sync.Mutex
	failures map[uuid.UUID]int
}

func newMonitor(svc *service, alerts Alerts) *monitor {
	return &monitor{
		svc: svc, alerts: alerts, interval: healthInterval, timeout: healthTimeout, slow: healthSlow,
		failures: map[uuid.UUID]int{},
	}
}

func (m *monitor) run(ctx context.Context) {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	for {
		m.check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// check probes all providers at once, so a slow one does not delay the others.
func (m *monitor) check(ctx context.Context) {
	providers, err := dbgen.New(m.svc.deps.DB.Pool).ListProviders(ctx)
	if err != nil {
		if ctx.Err() == nil {
			m.svc.deps.Logger.Warn("health check: list providers", slog.Any("error", err))
		}
		return
	}
	var wg sync.WaitGroup
	for _, p := range providers {
		wg.Go(func() {
			if err := m.probe(ctx, p); err != nil && ctx.Err() == nil {
				m.svc.deps.Logger.Warn("health check failed to record",
					slog.String("provider", p.Slug), slog.Any("error", err))
			}
		})
	}
	wg.Wait()
}

// probe checks one provider and records the result. A disabled provider is not
// called, and no longer counts as down.
func (m *monitor) probe(ctx context.Context, p dbgen.Provider) error {
	if !p.Enabled {
		m.count(p.ID, false)
		if p.Health != dbgen.HealthStatusDown {
			return nil
		}
		return m.record(ctx, p, dbgen.HealthStatusUnknown, nil)
	}

	var latency time.Duration
	adapter, err := m.svc.adapter(p)
	if err == nil {
		callCtx, cancel := context.WithTimeout(ctx, m.timeout)
		defer cancel()
		latency, err = adapter.Health(callCtx)
	}
	if ctx.Err() != nil {
		return nil // shutting down says nothing about the provider
	}

	failures := m.count(p.ID, err != nil)
	if err != nil {
		status := p.Health
		if failures >= downAfter {
			status = dbgen.HealthStatusDown
		}
		return m.record(ctx, p, status, nil)
	}
	status := dbgen.HealthStatusHealthy
	if latency >= m.slow {
		status = dbgen.HealthStatusSlow
	}
	millis := int32(latency.Milliseconds())
	return m.record(ctx, p, status, &millis)
}

// count updates and returns the failures in a row of a provider.
func (m *monitor) count(id uuid.UUID, failed bool) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !failed {
		delete(m.failures, id)
		return 0
	}
	m.failures[id]++
	return m.failures[id]
}

// record opens or resolves the alert before saving the status. If the alert
// fails, the old status stays and the next check tries the change again.
func (m *monitor) record(ctx context.Context, p dbgen.Provider, status dbgen.HealthStatus, latencyMS *int32) error {
	wasDown, isDown := p.Health == dbgen.HealthStatusDown, status == dbgen.HealthStatusDown
	switch {
	case isDown && !wasDown:
		message := fmt.Sprintf("Provider %s is not responding", p.Slug)
		if err := m.alerts.OpenAlert(ctx, alertDown, "critical", message, "provider", p.ID); err != nil {
			return err
		}
		m.svc.deps.Logger.Warn("provider is down", slog.String("provider", p.Slug))
	case wasDown && !isDown:
		if err := m.alerts.ResolveAlerts(ctx, alertDown, p.ID); err != nil {
			return err
		}
		m.svc.deps.Logger.Info("provider is no longer down", slog.String("provider", p.Slug))
	}
	now := m.svc.deps.Clock.Now()
	err := dbgen.New(m.svc.deps.DB.Pool).SetProviderHealth(ctx, dbgen.SetProviderHealthParams{
		ID: p.ID, Health: status, HealthCheckedAt: &now, HealthLatencyMs: latencyMS,
	})
	if err != nil {
		return fmt.Errorf("catalog: save health: %w", err)
	}
	return nil
}
