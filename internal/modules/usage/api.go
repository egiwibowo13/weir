// Package usage tracks rate limits, usage, cost, budgets and alerts.
package usage

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/apps"
)

// Service is the only surface other modules may use.
type Service interface {
	// OpenAlert records an alert, unless one of the same kind is already open
	// for refID. The message must not hold sensitive data.
	OpenAlert(ctx context.Context, kind, severity, message, refType string, refID uuid.UUID) error
	// ResolveAlerts closes the open alerts of a kind for refID.
	ResolveAlerts(ctx context.Context, kind string, refID uuid.UUID) error
	// BudgetStates returns the budget and what is spent of it this month for each
	// of ids, of one scope. Ids without a budget are left out.
	BudgetStates(ctx context.Context, scope string, ids []uuid.UUID) (map[uuid.UUID]BudgetState, error)
}

// Scopes of a budget.
const (
	ScopeApplication = "application"
	ScopeAPIKey      = "api_key"
)

// What happens when a budget is spent.
const (
	OnExhaustBlock = "block"
	OnExhaustAlert = "alert"
	OnExhaustLocal = "local"
)

// BudgetState is a budget and what is spent of it in the current period.
type BudgetState struct {
	MonthlyLimit decimal.Decimal
	Spent        decimal.Decimal
	AlertPct     int
}

// Budgets checks the budgets of a request before it is sent.
type Budgets interface {
	// Check says what happens to a request of the principal. A budget that
	// cannot be read lets the request through (plan 8.7).
	Check(ctx context.Context, p apps.Principal) BudgetVerdict
}

// BudgetVerdict is the answer of Budgets.
type BudgetVerdict struct {
	// Action is empty while no budget is spent, and otherwise OnExhaustBlock or
	// OnExhaustLocal. A spent budget that only alerts leaves it empty.
	Action string
	// Unavailable means that a budget could not be checked and was let through.
	Unavailable bool
}

// BudgetCounter holds what is spent in the current period of a budget, so that
// all instances see the same total (plan 8.7, 9).
type BudgetCounter interface {
	// Add counts usd and returns the total of the period.
	Add(ctx context.Context, scope string, scopeID string, periodKey string, usd decimal.Decimal) (total decimal.Decimal, err error)
	// Get returns the total of the period. A counter that is gone is built again
	// from the daily usage.
	Get(ctx context.Context, scope string, scopeID string, periodKey string) (decimal.Decimal, error)
}

// Cost prices tokens with the prices of a model per million tokens. It returns
// nil when the price is not known for tokens that were used, or when nothing
// was used.
func Cost(tokensIn, tokensOut int, priceIn, priceOut *decimal.Decimal) *decimal.Decimal {
	if tokensIn+tokensOut <= 0 || (tokensIn > 0 && priceIn == nil) || (tokensOut > 0 && priceOut == nil) {
		return nil
	}
	total := decimal.Zero
	if tokensIn > 0 {
		total = total.Add(priceIn.Mul(decimal.NewFromInt(int64(tokensIn))))
	}
	if tokensOut > 0 {
		total = total.Add(priceOut.Mul(decimal.NewFromInt(int64(tokensOut))))
	}
	total = total.Div(decimal.NewFromInt(1_000_000))
	return &total
}

// Limiter applies the rate limits of API keys and applications.
type Limiter interface {
	// AllowRequest counts one request against the limits of its key and
	// application.
	AllowRequest(ctx context.Context, p apps.Principal) Verdict
	// Allow counts one request against a limit per minute. With an error ok is
	// true, as limits fail open.
	Allow(ctx context.Context, key string, limitPerMin int) (ok bool, retryAfter time.Duration, err error)
	// TakeTokens counts the estimated tokens of a request against the limit per
	// minute of an application.
	TakeTokens(ctx context.Context, applicationID uuid.UUID, tokens, limitPerMin int) TokenVerdict
}

// Recorder counts requests into the usage of each day, key and model.
type Recorder interface {
	// Record counts one request. It does not wait for the database.
	Record(r Record)
}

// Record is what one request used. It holds identifiers and counts only.
type Record struct {
	APIKeyID      uuid.UUID
	ApplicationID uuid.UUID
	ModelID       uuid.UUID
	TokensIn      int
	TokensOut     int
	CostUSD       decimal.Decimal // zero when not known
	// Decision is the one of the audit event. Only those below have a counter.
	Decision string
	// CheckFailed means that the request went on although a privacy check was
	// unavailable (plan 8.4, Balanced mode). It opens an alert.
	CheckFailed bool
}

// Decisions that usage counts.
const (
	DecisionMasked      = "masked"
	DecisionKeptLocal   = "kept_local"
	DecisionBlocked     = "blocked"
	DecisionRateLimited = "rate_limited"
)

// Verdict is the answer of the limiter.
type Verdict struct {
	OK         bool
	RetryAfter time.Duration // when not OK
	// Unavailable means that a limit could not be checked and was let through.
	Unavailable bool
}

// TokenVerdict is the answer for tokens. Settle replaces the estimate with the
// real count; it is nil when nothing was counted.
type TokenVerdict struct {
	Verdict
	Settle func(ctx context.Context, actual int)
}
