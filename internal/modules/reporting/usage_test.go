package reporting

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// budgets stands in for the usage module.
type budgets struct{ usage.Service }

func (budgets) BudgetStates(_ context.Context, scope string, ids []uuid.UUID) (map[uuid.UUID]usage.BudgetState, error) {
	out := map[uuid.UUID]usage.BudgetState{}
	if scope == usage.ScopeAPIKey && len(ids) > 0 {
		out[ids[0]] = usage.BudgetState{MonthlyLimit: decimal.NewFromInt(3000), Spent: decimal.NewFromInt(2140), AlertPct: 80}
	}
	return out, nil
}

func getUsage(database *db.DB, query string) *httptest.ResponseRecorder {
	m := New(Deps{DB: database, Clock: &fixedClock{now}, Classifier: classifier{}})
	m.UseBudgets(budgets{})
	r := chi.NewRouter()
	m.Routes(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/usage"+query, nil))
	return rec
}

func TestUsageReport(t *testing.T) {
	ctx := context.Background()
	database := migrated(t)
	f := seedCatalog(t, database)
	key, other := uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := database.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`update models set price_in_per_mtok = 3, price_out_per_mtok = 15 where id = $1`, f.cloudModel)
	exec(`insert into api_keys (id, application_id, name, kind, prefix, last4, key_hash) values ($1, $2, 'Production', 'live', 'wr_live_3f9a', '3f9a', '\x01')`, key, f.app)
	exec(`insert into api_keys (id, application_id, name, kind, prefix, last4, key_hash) values ($1, $2, 'Batch', 'live', 'wr_live_c07d', 'c07d', '\x02')`, other, f.app)
	row := func(day string, k, model uuid.UUID, requests, in, out int, cost string, masked int) {
		exec(`insert into usage_daily (day, api_key_id, application_id, model_id, requests, tokens_in, tokens_out, cost_usd, masked, rate_limited)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, 1)`, day, k, f.app, model, requests, in, out, cost, masked)
	}
	// now is 2026-12-15.
	row("2026-12-15", key, f.cloudModel, 10, 1000, 2000, "1.5", 2)
	row("2026-12-14", key, f.cloudModel, 5, 500, 500, "0.5", 1)
	row("2026-12-14", key, f.localModel, 4, 100, 100, "0", 0)
	row("2026-12-05", other, f.localModel, 7, 70, 70, "0", 0)
	row("2026-11-01", key, f.cloudModel, 99, 1, 1, "9", 0) // out of every range

	type report struct {
		Totals struct {
			Requests int64   `json:"requests"`
			TokensIn int64   `json:"tokens_in"`
			Cost     *string `json:"cost_usd"`
		} `json:"totals"`
		Keys []struct {
			ID          uuid.UUID `json:"api_key_id"`
			Name        string    `json:"name"`
			Application string    `json:"application"`
			Requests    int64     `json:"requests"`
			Masked      int64     `json:"masked"`
			RateLimited int64     `json:"rate_limited"`
			Cost        *string   `json:"cost_usd"`
			Budget      *struct {
				Limit string `json:"monthly_limit_usd"`
				Spent string `json:"spent_usd"`
				Pct   int    `json:"alert_pct"`
			} `json:"budget"`
		} `json:"keys"`
		Days []struct {
			Day      string  `json:"day"`
			Requests int64   `json:"requests"`
			Cost     *string `json:"cost_usd"`
		} `json:"days"`
		Models []struct {
			Model    string  `json:"model"`
			Requests int64   `json:"requests"`
			Cost     *string `json:"cost_usd"`
		} `json:"models"`
	}
	read := func(query string) report {
		t.Helper()
		rec := getUsage(database, query)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		var out report
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	all := read("?range=30d")
	if all.Totals.Requests != 26 || all.Totals.TokensIn != 1670 || all.Totals.Cost == nil || *all.Totals.Cost != "2.000000" {
		t.Errorf("totals %+v", all.Totals)
	}
	if len(all.Keys) != 2 || all.Keys[0].Name != "Production" || all.Keys[0].Requests != 19 || all.Keys[0].Masked != 3 ||
		all.Keys[0].RateLimited != 3 || all.Keys[0].Application != "Support Copilot" {
		t.Fatalf("keys %+v", all.Keys)
	}
	if b := all.Keys[0].Budget; b == nil || b.Limit != "3000.000000" || b.Spent != "2140.000000" || b.Pct != 80 {
		t.Errorf("budget %+v", all.Keys[0].Budget)
	}
	if all.Keys[1].Budget != nil {
		t.Errorf("a key without a budget has %+v", all.Keys[1].Budget)
	}
	// The key that used only a local model without a price has no cost.
	if all.Keys[1].Cost != nil {
		t.Errorf("cost of the key without prices: %v", *all.Keys[1].Cost)
	}
	if len(all.Days) != 30 || all.Days[29].Day != "2026-12-15" || all.Days[29].Requests != 10 || all.Days[0].Requests != 0 {
		t.Errorf("days %+v", all.Days)
	}
	if len(all.Models) != 2 || all.Models[0].Model != "Claude Sonnet" || all.Models[0].Cost == nil || all.Models[1].Cost != nil {
		t.Errorf("models %+v", all.Models)
	}

	if week := read("?range=7d"); week.Totals.Requests != 19 || len(week.Days) != 7 {
		t.Errorf("week %+v", week.Totals)
	}
	if today := read("?range=24h"); today.Totals.Requests != 10 || len(today.Days) != 1 {
		t.Errorf("today %+v", today.Totals)
	}
	if one := read("?api_key_id=" + other.String()); one.Totals.Requests != 7 || len(one.Keys) != 1 || one.Keys[0].Name != "Batch" {
		t.Errorf("one key %+v", one)
	}
	if none := read("?application_id=" + uuid.NewString()); none.Totals.Requests != 0 || len(none.Keys) != 0 || none.Totals.Cost != nil {
		t.Errorf("another application %+v", none)
	}
	for _, query := range []string{"?range=1y", "?application_id=x", "?api_key_id=x"} {
		if rec := getUsage(database, query); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", query, rec.Code)
		}
	}
}
