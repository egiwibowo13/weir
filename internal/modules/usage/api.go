// Package usage tracks rate limits, usage, cost, budgets and alerts.
package usage

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/weirhq/weir/internal/modules/apps"
)

// Service is the only surface other modules may use.
type Service interface {
	// OpenAlert records an alert, unless one of the same kind is already open
	// for refID. The message must not hold sensitive data.
	OpenAlert(ctx context.Context, kind, severity, message, refType string, refID uuid.UUID) error
	// ResolveAlerts closes the open alerts of a kind for refID.
	ResolveAlerts(ctx context.Context, kind string, refID uuid.UUID) error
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
