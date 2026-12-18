package reporting

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/reporting/dbgen"
	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// usageDays is how many days, today included, each range of the usage report
// covers. Usage is counted per day, so 24h is today.
var usageDays = map[string]int{"24h": 1, "7d": 7, "30d": 30}

// UsageFilter narrows the usage report.
type UsageFilter struct {
	Range         string
	ApplicationID *uuid.UUID
	APIKeyID      *uuid.UUID
}

type usageTotals struct {
	Requests  int64   `json:"requests"`
	TokensIn  int64   `json:"tokens_in"`
	TokensOut int64   `json:"tokens_out"`
	CostUSD   *string `json:"cost_usd"`
}

type budgetState struct {
	MonthlyLimitUSD string `json:"monthly_limit_usd"`
	SpentUSD        string `json:"spent_usd"`
	AlertPct        int    `json:"alert_pct"`
}

type keyUsage struct {
	usageTotals
	APIKeyID      uuid.UUID    `json:"api_key_id"`
	Name          string       `json:"name"`
	Prefix        string       `json:"prefix"`
	Last4         string       `json:"last4"`
	ApplicationID uuid.UUID    `json:"application_id"`
	Application   string       `json:"application"`
	Masked        int64        `json:"masked"`
	KeptLocal     int64        `json:"kept_local"`
	Blocked       int64        `json:"blocked"`
	RateLimited   int64        `json:"rate_limited"`
	LastUsedAt    *time.Time   `json:"last_used_at"`
	Budget        *budgetState `json:"budget"`
}

type dayUsage struct {
	usageTotals
	Day string `json:"day"`
}

type modelUsage struct {
	usageTotals
	ModelID uuid.UUID `json:"model_id"`
	Model   string    `json:"model"`
}

// UsageReport is the data of the Usage page. It holds names, ids and counts.
type UsageReport struct {
	Totals usageTotals  `json:"totals"`
	Keys   []keyUsage   `json:"keys"`
	Days   []dayUsage   `json:"days"`
	Models []modelUsage `json:"models"`
}

// cost shows a sum as an amount only when a model with a price was used.
func cost(sum decimal.Decimal, priced bool) *string {
	if !priced {
		return nil
	}
	out := sum.StringFixed(6)
	return &out
}

// Usage returns what the usage of the range says, for all keys or those of the
// filter.
func (s service) Usage(ctx context.Context, f UsageFilter) (UsageReport, error) {
	n, ok := usageDays[f.Range]
	if !ok {
		return UsageReport{}, ErrUnknownRange
	}
	now := s.deps.Clock.Now().UTC()
	until := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	since := until.AddDate(0, 0, -(n - 1))
	q := dbgen.New(s.deps.DB.Pool)

	totals, err := q.UsageTotals(ctx, dbgen.UsageTotalsParams{Since: since, Until: until, ApplicationID: f.ApplicationID, ApiKeyID: f.APIKeyID})
	if err != nil {
		return UsageReport{}, fmt.Errorf("reporting: usage totals: %w", err)
	}
	out := UsageReport{
		Totals: usageTotals{totals.Requests, totals.TokensIn, totals.TokensOut, cost(totals.CostUsd, totals.Priced)},
		Keys:   []keyUsage{}, Days: make([]dayUsage, 0, n), Models: []modelUsage{},
	}

	keys, err := q.UsageKeys(ctx, dbgen.UsageKeysParams{Since: since, Until: until, ApplicationID: f.ApplicationID, ApiKeyID: f.APIKeyID})
	if err != nil {
		return UsageReport{}, fmt.Errorf("reporting: usage keys: %w", err)
	}
	ids := make([]uuid.UUID, len(keys))
	for i, k := range keys {
		ids[i] = k.ApiKeyID
	}
	var budgets map[uuid.UUID]usage.BudgetState
	if s.deps.Budgets != nil && len(ids) > 0 {
		if budgets, err = s.deps.Budgets.BudgetStates(ctx, usage.ScopeAPIKey, ids); err != nil {
			// The page is still useful without the budgets.
			s.deps.Logger.WarnContext(ctx, "budgets could not be read", slog.String("error", err.Error()))
		}
	}
	for _, k := range keys {
		row := keyUsage{
			usageTotals: usageTotals{k.Requests, k.TokensIn, k.TokensOut, cost(k.CostUsd, k.Priced)},
			APIKeyID:    k.ApiKeyID, Name: k.Name, Prefix: k.Prefix, Last4: k.Last4,
			ApplicationID: k.ApplicationID, Application: k.Application,
			Masked: k.Masked, KeptLocal: k.KeptLocal, Blocked: k.Blocked, RateLimited: k.RateLimited, LastUsedAt: k.LastUsedAt,
		}
		if b, ok := budgets[k.ApiKeyID]; ok {
			row.Budget = &budgetState{b.MonthlyLimit.StringFixed(6), b.Spent.StringFixed(6), b.AlertPct}
		}
		out.Keys = append(out.Keys, row)
	}

	days, err := q.UsageDays(ctx, dbgen.UsageDaysParams{Since: since, Until: until, ApplicationID: f.ApplicationID, ApiKeyID: f.APIKeyID})
	if err != nil {
		return UsageReport{}, fmt.Errorf("reporting: usage days: %w", err)
	}
	byDay := map[string]dbgen.UsageDaysRow{}
	for _, d := range days {
		byDay[d.Day.Format(time.DateOnly)] = d
	}
	// Days without requests are listed too, so that a chart shows the gaps.
	for i := range n {
		day := since.AddDate(0, 0, i).Format(time.DateOnly)
		d := byDay[day]
		out.Days = append(out.Days, dayUsage{usageTotals{d.Requests, d.TokensIn, d.TokensOut, cost(d.CostUsd, d.Priced)}, day})
	}

	models, err := q.UsageModels(ctx, dbgen.UsageModelsParams{Since: since, Until: until, ApplicationID: f.ApplicationID, ApiKeyID: f.APIKeyID})
	if err != nil {
		return UsageReport{}, fmt.Errorf("reporting: usage models: %w", err)
	}
	for _, m := range models {
		out.Models = append(out.Models, modelUsage{
			usageTotals{m.Requests, m.TokensIn, m.TokensOut, cost(m.CostUsd, m.Priced)}, m.ModelID, m.Model,
		})
	}
	return out, nil
}

func (m *Module) usageReport(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filter := UsageFilter{Range: query.Get("range")}
	if filter.Range == "" {
		filter.Range = "30d"
	}
	invalid := map[string]string{}
	filter.ApplicationID = optionalID(query.Get("application_id"), "application_id", invalid)
	filter.APIKeyID = optionalID(query.Get("api_key_id"), "api_key_id", invalid)
	if _, ok := usageDays[filter.Range]; !ok {
		invalid["range"] = "Must be 24h, 7d or 30d"
	}
	if len(invalid) > 0 {
		apierror.WriteAdmin(w, &apierror.Error{
			Status: http.StatusBadRequest, Code: "validation_failed", Message: "Check the highlighted fields", Fields: invalid,
		})
		return
	}
	report, err := service{deps: m.deps}.Usage(r.Context(), filter)
	if err != nil {
		if !errors.Is(err, ErrUnknownRange) {
			m.deps.Logger.ErrorContext(r.Context(), "usage could not be read",
				slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		}
		apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "Internal error"})
		return
	}
	httpx.JSON(w, http.StatusOK, report)
}

// optionalID reads an ID of the query, and notes in invalid when it is not one.
func optionalID(value, field string, invalid map[string]string) *uuid.UUID {
	if value == "" {
		return nil
	}
	id, err := uuid.Parse(value)
	if err != nil {
		invalid[field] = "Must be an ID"
		return nil
	}
	return &id
}
