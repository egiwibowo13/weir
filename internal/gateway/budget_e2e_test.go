package gateway

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/shopspring/decimal"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
)

// setBudget stores a budget for the application that the mode names.
func setBudget(t *testing.T, e *privacyEnv, mode, limit, onExhaust string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.database.Pool.QueryRow(context.Background(), `select id from applications where name = $1`, mode).Scan(&id); err != nil {
		t.Fatal(err)
	}
	_, err := e.database.Pool.Exec(context.Background(), `
		insert into budgets (id, scope, scope_id, monthly_limit_usd, alert_pct, on_exhaust)
		values ($1, 'application', $2, $3, 50, $4)`, uuid.New(), id, limit, onExhaust)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func countRows(t *testing.T, e *privacyEnv, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.database.Pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Each request of the mock costs 5 tokens in at 10 and 7 out at 30 per million:
// 0.00026 dollars.
func TestBudgets(t *testing.T) {
	ctx := context.Background()
	container, err := redis.Run(ctx, "redis:7-alpine")
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	url, err := container.ConnectionString(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client, err := cache.Open(url, prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	e := privacySetup(t, config.NER{})
	e.cloud.usage, e.local.usage = mockUsage, mockUsage
	blocking := setBudget(t, e, "balanced", "0.0005", "block")
	setBudget(t, e, "monitor", "0.0003", "local")
	alerting := setBudget(t, e, "strict", "0.0003", "alert")

	module := usage.New(usage.Deps{DB: e.database, Cache: client, Clock: clock.System{}})
	e.recorder, e.budgets = module.Recorder(), module.Budgets()
	e.url = e.serve(nil)
	runCtx, stop := context.WithCancel(ctx)
	var running sync.WaitGroup
	running.Go(func() { module.Run(runCtx) })
	t.Cleanup(func() { stop(); running.Wait() })

	send := func(mode string) reply {
		return e.post(t, mode, "/chat/completions", chat("chat", "halo"), "")
	}
	// Spending is counted within a second, so a budget is spent after a while.
	until := func(mode string, done func(reply) bool) reply {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			r := send(mode)
			if done(r) {
				return r
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %d %s", mode, r.status, r.body)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}

	// Block: the budget of 0.0005 holds two requests.
	refused := until("balanced", func(r reply) bool { return r.status == 429 })
	if !strings.Contains(refused.body, `"code":"budget_exceeded"`) || refused.header.Get("Retry-After") != "" {
		t.Errorf("%v %s", refused.header, refused.body)
	}

	// Local: once spent, the request goes to the local model.
	e.local.received()
	until("monitor", func(reply) bool { return e.local.received() != "" })

	// Alert only: the request goes on, and alerts are open.
	until("strict", func(reply) bool {
		return countRows(t, e, `select count(*) from alerts where kind = 'budget_exhausted' and ref_id = $1 and resolved_at is null`, alerting) == 1
	})
	if got := send("strict"); got.status != 200 {
		t.Errorf("alert only: %d %s", got.status, got.body)
	}
	if n := countRows(t, e, `select count(*) from alerts where kind = 'budget_threshold' and ref_id = $1 and resolved_at is null`, alerting); n != 1 {
		t.Errorf("%d threshold alerts", n)
	}
	for range 50 { // the alert follows the counter by a moment
		if countRows(t, e, `select count(*) from alerts where kind = 'budget_exhausted' and ref_id = $1 and resolved_at is null`, blocking) == 1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if n := countRows(t, e, `select count(*) from alerts where kind = 'budget_exhausted' and ref_id = $1 and resolved_at is null`, blocking); n != 1 {
		t.Errorf("%d exhausted alerts for the blocking budget", n)
	}

	stop()
	running.Wait()
	e.flush()
	// The cost is in the audit trail and in the daily usage.
	if n := countRows(t, e, `select count(*) from audit_events where kind = 'request' and cost_usd = 0.00026`); n < 2 {
		t.Errorf("%d events with a cost", n)
	}
	if n := countRows(t, e, `select count(*) from audit_events where decision = 'budget_blocked' and cost_usd is null`); n < 1 {
		t.Errorf("%d budget blocked events", n)
	}
	var cost decimal.Decimal
	err = e.database.Pool.QueryRow(ctx, `select coalesce(sum(cost_usd), 0) from usage_daily where application_id = $1`, blocking).Scan(&cost)
	// Requests that came before the spending was counted still went through.
	if err != nil || cost.LessThan(decimal.RequireFromString("0.00052")) || !cost.Mod(decimal.RequireFromString("0.00026")).IsZero() {
		t.Errorf("daily cost %s: %v", cost, err)
	}
}
