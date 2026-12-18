package usage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/shopspring/decimal"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/usage/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/cache"
)

func dec(s string) *decimal.Decimal {
	d := decimal.RequireFromString(s)
	return &d
}

func TestCost(t *testing.T) {
	for _, tt := range []struct {
		name          string
		in, out       int
		priceIn, out2 *decimal.Decimal
		want          string // empty is unknown
	}{
		{"both priced", 1_000_000, 500_000, dec("3"), dec("15"), "10.5"},
		{"small request", 5, 7, dec("10"), dec("30"), "0.00026"},
		{"no price", 100, 100, nil, nil, ""},
		{"input price missing", 100, 100, nil, dec("15"), ""},
		{"output price missing but unused", 1_000_000, 0, dec("3"), nil, "3"},
		{"free local model", 100, 100, dec("0"), dec("0"), "0"},
		{"nothing used", 0, 0, dec("3"), dec("15"), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Cost(tt.in, tt.out, tt.priceIn, tt.out2)
			switch {
			case tt.want == "" && got != nil:
				t.Errorf("got %s, want unknown", got)
			case tt.want != "" && (got == nil || !got.Equal(decimal.RequireFromString(tt.want))):
				t.Errorf("got %v, want %s", got, tt.want)
			}
		})
	}
}

func TestPeriodStart(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name  string
		now   time.Time
		reset int
		loc   *time.Location
		want  string
	}{
		{"first of the month", time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC), 1, time.UTC, "2026-12-01"},
		{"before the reset day", time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC), 20, time.UTC, "2026-11-20"},
		{"on the reset day", time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), 20, time.UTC, "2026-12-20"},
		{"into the previous year", time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC), 15, time.UTC, "2025-12-15"},
		{"the date of the organization", time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC), 1, jakarta, "2027-01-01"},
		{"still the old day in UTC", time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC), 1, time.UTC, "2026-12-01"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := periodStart(tt.now, tt.reset, tt.loc).Format(periodLayout); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

type zone string

func (z zone) Timezone(context.Context) (string, error) { return string(z), nil }

// The counter is built from the stored usage when it is missing, adds up across
// instances and is built again when Redis is emptied.
func TestBudgetCounter(t *testing.T) {
	ctx := context.Background()
	database, key, app, model := usageFixture(t)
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
	clock := &fixedClock{at: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
	deps := Deps{DB: database, Cache: client, Clock: clock, Zoner: zone("UTC")}
	one, two := New(deps), New(deps)

	// 3 dollars of this month are stored, and 9 of the month before.
	q := dbgen.New(database.Pool)
	for day, cost := range map[string]string{"2026-12-02": "3", "2026-11-28": "9"} {
		d, _ := time.Parse(time.DateOnly, day)
		if err := q.AddDailyUsage(ctx, dbgen.AddDailyUsageParams{
			Day: d, ApiKeyID: key, ApplicationID: app, ModelID: model, Requests: 1, CostUsd: decimal.RequireFromString(cost),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := q.UpsertBudget(ctx, dbgen.UpsertBudgetParams{
		ID: uuid.New(), Scope: ScopeApplication, ScopeID: app, MonthlyLimitUsd: decimal.RequireFromString("5"),
		ResetDay: 1, AlertPct: 80, OnExhaust: dbgen.BudgetActionBlock,
	}); err != nil {
		t.Fatal(err)
	}
	principal := apps.Principal{ApplicationID: app, APIKeyID: key}

	if got := one.Budgets().Check(ctx, principal); got.Action != "" || got.Unavailable {
		t.Fatalf("3 of 5 are spent: %+v", got)
	}
	// Both instances add to the same counter, which started at 3.
	if err := one.budgets.spend(ctx, key, app, decimal.RequireFromString("1.5")); err != nil {
		t.Fatal(err)
	}
	if err := two.budgets.spend(ctx, key, app, decimal.RequireFromString("0.5")); err != nil {
		t.Fatal(err)
	}
	total, err := one.budgets.Get(ctx, ScopeApplication, app.String(), "2026-12-01")
	if err != nil || !total.Equal(decimal.RequireFromString("5")) {
		t.Fatalf("total %s: %v", total, err)
	}
	// Instances keep budgets for a few seconds, so the second one is told.
	two.budgets.invalidate()
	if got := two.Budgets().Check(ctx, principal); got.Action != OnExhaustBlock {
		t.Errorf("5 of 5 are spent: %+v", got)
	}

	// Redis loses its data: the counter comes back from the stored usage.
	if err := client.Redis().FlushAll(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	if total, err = one.budgets.Get(ctx, ScopeApplication, app.String(), "2026-12-01"); err != nil || !total.Equal(decimal.NewFromInt(3)) {
		t.Errorf("rebuilt total %s: %v", total, err)
	}

	// A new month starts from nothing: the stored 9 of November do not count.
	clock.at = time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	one.budgets.invalidate()
	if got := one.Budgets().Check(ctx, principal); got.Action != "" {
		t.Errorf("new period: %+v", got)
	}

	// Without a budget nothing is checked, and a budget on another scope is left alone.
	if got := one.Budgets().Check(ctx, apps.Principal{ApplicationID: uuid.New(), APIKeyID: uuid.New()}); got.Action != "" || got.Unavailable {
		t.Errorf("no budget: %+v", got)
	}
}

// Redis that is gone lets requests through and says so.
func TestBudgetFailsOpen(t *testing.T) {
	ctx := context.Background()
	database, key, app, _ := usageFixture(t)
	client, err := cache.Open("redis://127.0.0.1:1", prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	m := New(Deps{DB: database, Cache: client, Clock: &fixedClock{at: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}})
	if _, err := dbgen.New(database.Pool).UpsertBudget(ctx, dbgen.UpsertBudgetParams{
		ID: uuid.New(), Scope: ScopeAPIKey, ScopeID: key, MonthlyLimitUsd: decimal.NewFromInt(1),
		ResetDay: 1, AlertPct: 80, OnExhaust: dbgen.BudgetActionBlock,
	}); err != nil {
		t.Fatal(err)
	}
	got := m.Budgets().Check(ctx, apps.Principal{ApplicationID: app, APIKeyID: key})
	if got.Action != "" || !got.Unavailable {
		t.Errorf("%+v", got)
	}
}

// admin sends a request to the budget routes of the module.
func admin(m *Module, method, path, body string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	m.Routes(r)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestBudgetRoutes(t *testing.T) {
	database, key, app, _ := usageFixture(t)
	m := New(Deps{DB: database, Clock: &fixedClock{at: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}})
	path := "/budgets/api_key/" + key.String()

	for _, tt := range []struct {
		name, method, path, body string
		status                   int
		contains                 string
	}{
		{"set with defaults", http.MethodPut, path, `{"monthly_limit_usd":"3000"}`, 200,
			`"monthly_limit_usd":"3000.000000","reset_day":1,"alert_pct":80,"on_exhaust":"block","email_alerts":false,"spent_usd":"0.000000"`},
		{"replace", http.MethodPut, path, `{"monthly_limit_usd":"10.5","reset_day":15,"alert_pct":50,"on_exhaust":"local","email_alerts":true}`, 200,
			`"reset_day":15,"alert_pct":50,"on_exhaust":"local","email_alerts":true`},
		{"application scope", http.MethodPut, "/budgets/application/" + app.String(), `{"monthly_limit_usd":"1","on_exhaust":"alert"}`, 200, `"scope":"application"`},
		{"not an amount", http.MethodPut, path, `{"monthly_limit_usd":"lots"}`, 400, `"monthly_limit_usd"`},
		{"zero", http.MethodPut, path, `{"monthly_limit_usd":"0"}`, 400, `"monthly_limit_usd"`},
		{"too large", http.MethodPut, path, `{"monthly_limit_usd":"1000000"}`, 400, `"monthly_limit_usd"`},
		{"bad reset day", http.MethodPut, path, `{"monthly_limit_usd":"5","reset_day":29}`, 400, `"reset_day"`},
		{"bad percentage", http.MethodPut, path, `{"monthly_limit_usd":"5","alert_pct":0}`, 400, `"alert_pct"`},
		{"bad action", http.MethodPut, path, `{"monthly_limit_usd":"5","on_exhaust":"stop"}`, 400, `"on_exhaust"`},
		{"unknown scope", http.MethodPut, "/budgets/team/" + key.String(), `{"monthly_limit_usd":"5"}`, 404, ""},
		{"list", http.MethodGet, "/budgets", "", 200, `"next_cursor":null`},
		{"delete", http.MethodDelete, path, "", 204, ""},
		{"delete again", http.MethodDelete, path, "", 404, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := admin(m, tt.method, tt.path, tt.body)
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.contains) {
				t.Errorf("%d %s", rec.Code, rec.Body)
			}
		})
	}
	if rec := admin(m, http.MethodGet, "/budgets", ""); strings.Contains(rec.Body.String(), "api_key") || !strings.Contains(rec.Body.String(), "application") {
		t.Errorf("after the delete: %s", rec.Body)
	}
}
