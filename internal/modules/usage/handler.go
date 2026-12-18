package usage

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/modules/usage/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// maxLimitUSD is the most the column of a budget holds.
var maxLimitUSD = decimal.NewFromInt(999_999)

var amountPattern = regexp.MustCompile(`^\d+(\.\d+)?$`)

// budgetBody is a budget as the admin API shows it.
type budgetBody struct {
	Scope           string    `json:"scope"`
	ScopeID         uuid.UUID `json:"scope_id"`
	MonthlyLimitUSD string    `json:"monthly_limit_usd"`
	ResetDay        int       `json:"reset_day"`
	AlertPct        int       `json:"alert_pct"`
	OnExhaust       string    `json:"on_exhaust"`
	EmailAlerts     bool      `json:"email_alerts"`
	SpentUSD        string    `json:"spent_usd"`
}

type budgetInput struct {
	MonthlyLimitUSD string `json:"monthly_limit_usd"`
	ResetDay        *int   `json:"reset_day"`
	AlertPct        *int   `json:"alert_pct"`
	OnExhaust       string `json:"on_exhaust"`
	EmailAlerts     bool   `json:"email_alerts"`
}

func (m *Module) body(ctx context.Context, row dbgen.Budget) (budgetBody, error) {
	cfg := budgetConfig{limit: row.MonthlyLimitUsd, resetDay: int(row.ResetDay), alertPct: int(row.AlertPct), action: string(row.OnExhaust)}
	state, err := m.budgets.state(ctx, budgetKey{row.Scope, row.ScopeID}, cfg)
	if err != nil {
		return budgetBody{}, err
	}
	return budgetBody{
		Scope: row.Scope, ScopeID: row.ScopeID, MonthlyLimitUSD: row.MonthlyLimitUsd.StringFixed(6),
		ResetDay: int(row.ResetDay), AlertPct: int(row.AlertPct), OnExhaust: string(row.OnExhaust),
		EmailAlerts: row.EmailAlerts, SpentUSD: state.Spent.StringFixed(6),
	}, nil
}

func (m *Module) fail(w http.ResponseWriter, r *http.Request, err error) {
	m.deps.Logger.ErrorContext(r.Context(), "admin request failed",
		slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
	apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "Internal error"})
}

func notFound(w http.ResponseWriter) {
	apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Message: "Not found"})
}

func (m *Module) listBudgets(w http.ResponseWriter, r *http.Request) {
	page, apiErr := httpx.ParsePage(r)
	if apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	rows, err := dbgen.New(m.deps.DB.Pool).ListBudgetsPage(r.Context(), dbgen.ListBudgetsPageParams{After: page.After, Max: int32(page.Limit + 1)})
	if err != nil {
		m.fail(w, r, fmt.Errorf("usage: list budgets: %w", err))
		return
	}
	// The next page starts after the budget id, so the page keeps the rows.
	out := make([]budgetWithID, 0, len(rows))
	for _, row := range rows {
		b, err := m.body(r.Context(), row)
		if err != nil {
			m.fail(w, r, err)
			return
		}
		out = append(out, budgetWithID{id: row.ID, budgetBody: b})
	}
	result := httpx.NewPage(out, page.Limit, func(b budgetWithID) uuid.UUID { return b.id })
	data := make([]budgetBody, len(result.Data))
	for i, b := range result.Data {
		data[i] = b.budgetBody
	}
	httpx.JSON(w, http.StatusOK, httpx.Page[budgetBody]{Data: data, NextCursor: result.NextCursor})
}

type budgetWithID struct {
	id uuid.UUID
	budgetBody
}

// scopeOf reads the path of a budget and checks that its owner exists.
func (m *Module) scopeOf(w http.ResponseWriter, r *http.Request) (budgetKey, bool) {
	scope := chi.URLParam(r, "scope")
	id, err := uuid.Parse(chi.URLParam(r, "scope_id"))
	if err != nil || (scope != ScopeApplication && scope != ScopeAPIKey) {
		notFound(w)
		return budgetKey{}, false
	}
	return budgetKey{scope, id}, true
}

func (m *Module) owned(ctx context.Context, k budgetKey) (bool, error) {
	if m.deps.Apps == nil {
		return true, nil
	}
	names, labels, err := m.deps.Apps.Names(ctx, []uuid.UUID{k.id}, []uuid.UUID{k.id})
	if err != nil {
		return false, fmt.Errorf("usage: find owner of budget: %w", err)
	}
	if k.scope == ScopeAPIKey {
		_, ok := labels[k.id]
		return ok, nil
	}
	_, ok := names[k.id]
	return ok, nil
}

func (m *Module) setBudget(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.scopeOf(w, r)
	if !ok {
		return
	}
	var in budgetInput
	if apiErr := httpx.DecodeJSON(w, r, &in); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	params, invalid := validBudget(scope, in)
	if len(invalid) > 0 {
		apierror.WriteAdmin(w, &apierror.Error{
			Status: http.StatusBadRequest, Code: "validation_failed", Message: "Check the fields", Fields: invalid,
		})
		return
	}
	found, err := m.owned(r.Context(), scope)
	if err != nil {
		m.fail(w, r, err)
		return
	}
	if !found {
		notFound(w)
		return
	}
	id, err := uuid.NewV7()
	if err != nil {
		m.fail(w, r, fmt.Errorf("usage: budget id: %w", err))
		return
	}
	params.ID = id
	row, err := dbgen.New(m.deps.DB.Pool).UpsertBudget(r.Context(), params)
	if err != nil {
		m.fail(w, r, fmt.Errorf("usage: save budget: %w", err))
		return
	}
	// A new limit starts the alerts over, and other instances see it within
	// budgetsTTL.
	m.budgets.forget(r.Context(), scope)
	m.record(r.Context(), "budget_set", scope)
	out, err := m.body(r.Context(), row)
	if err != nil {
		m.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (m *Module) deleteBudget(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.scopeOf(w, r)
	if !ok {
		return
	}
	n, err := dbgen.New(m.deps.DB.Pool).DeleteBudget(r.Context(), dbgen.DeleteBudgetParams{Scope: scope.scope, ScopeID: scope.id})
	if err != nil {
		m.fail(w, r, fmt.Errorf("usage: delete budget: %w", err))
		return
	}
	if n == 0 {
		notFound(w)
		return
	}
	m.budgets.forget(r.Context(), scope)
	m.record(r.Context(), "budget_deleted", scope)
	w.WriteHeader(http.StatusNoContent)
}

func (m *Module) record(ctx context.Context, action string, scope budgetKey) {
	if m.deps.Audit == nil {
		return
	}
	ev := audit.Event{Kind: audit.KindAdmin, Action: action, TargetType: "budget", TargetID: scope.scope + ":" + scope.id.String()}
	if admin, ok := identity.AdminFrom(ctx); ok {
		ev.AdminID = &admin.ID
	}
	m.deps.Audit.Write(ev)
}

// validBudget checks the input and applies the defaults.
func validBudget(scope budgetKey, in budgetInput) (dbgen.UpsertBudgetParams, map[string]string) {
	invalid := map[string]string{}
	out := dbgen.UpsertBudgetParams{
		Scope: scope.scope, ScopeID: scope.id, ResetDay: 1, AlertPct: 80, OnExhaust: dbgen.BudgetActionBlock,
		EmailAlerts: in.EmailAlerts,
	}
	limit, err := decimal.NewFromString(in.MonthlyLimitUSD)
	switch {
	case !amountPattern.MatchString(in.MonthlyLimitUSD) || err != nil:
		invalid["monthly_limit_usd"] = "Enter an amount in USD"
	case !limit.IsPositive() || limit.GreaterThan(maxLimitUSD):
		invalid["monthly_limit_usd"] = "Must be more than 0 and at most 999,999"
	default:
		out.MonthlyLimitUsd = limit.Round(6)
	}
	if in.ResetDay != nil {
		if *in.ResetDay < 1 || *in.ResetDay > 28 {
			invalid["reset_day"] = "Must be from 1 to 28"
		} else {
			out.ResetDay = int32(*in.ResetDay)
		}
	}
	if in.AlertPct != nil {
		if *in.AlertPct < 1 || *in.AlertPct > 100 {
			invalid["alert_pct"] = "Must be from 1 to 100"
		} else {
			out.AlertPct = int32(*in.AlertPct)
		}
	}
	switch in.OnExhaust {
	case "":
	case OnExhaustBlock, OnExhaustAlert, OnExhaustLocal:
		out.OnExhaust = dbgen.BudgetAction(in.OnExhaust)
	default:
		invalid["on_exhaust"] = "Choose block, alert or local"
	}
	return out, invalid
}

// BudgetStates implements Service.
func (s service) BudgetStates(ctx context.Context, scope string, ids []uuid.UUID) (map[uuid.UUID]BudgetState, error) {
	budgets, err := s.engine.all(ctx)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]BudgetState{}
	for _, id := range ids {
		cfg, ok := budgets[budgetKey{scope, id}]
		if !ok {
			continue
		}
		state, err := s.engine.state(ctx, budgetKey{scope, id}, cfg)
		if err != nil {
			return nil, err
		}
		out[id] = state
	}
	return out, nil
}
