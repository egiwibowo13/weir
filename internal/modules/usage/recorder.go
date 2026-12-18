package usage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/usage/dbgen"
)

// Requests are added up in memory and written to usage_daily from one
// goroutine, so that no request waits for the database.

const (
	flushInterval = 10 * time.Second
	// spendInterval is how often cost is counted against budgets.
	spendInterval = time.Second
	// flushTimeout bounds one flush, and drainTimeout all that is tried at
	// shutdown.
	flushTimeout = 10 * time.Second
	drainTimeout = 15 * time.Second
	drainRetry   = 200 * time.Millisecond

	alertCheckFailed = "privacy_check_failed"
)

// rowKey is the primary key of usage_daily.
type rowKey struct {
	day           time.Time
	apiKey, model uuid.UUID
}

// totals is what is not written yet for one row.
type totals struct {
	application                                    uuid.UUID
	requests, masked, keptLocal, blocked, rejected int32
	tokensIn, tokensOut                            int64
	cost                                           decimal.Decimal
}

func (t totals) add(o totals) totals {
	t.application = o.application
	t.requests += o.requests
	t.masked += o.masked
	t.keptLocal += o.keptLocal
	t.blocked += o.blocked
	t.rejected += o.rejected
	t.tokensIn += o.tokensIn
	t.tokensOut += o.tokensOut
	t.cost = t.cost.Add(o.cost)
	return t
}

// spendKey is who a cost is counted for against budgets.
type spendKey struct{ apiKey, application uuid.UUID }

type recorder struct {
	deps     Deps
	budgets  *budgetEngine
	interval time.Duration

	mu      sync.Mutex
	pending map[rowKey]totals
	// spent is the cost not counted against budgets yet.
	spent map[spendKey]decimal.Decimal
	// checkFailed is set while the alert of a failed privacy check is not
	// recorded.
	checkFailed bool
}

func newRecorder(deps Deps, budgets *budgetEngine) *recorder {
	return &recorder{
		deps: deps, budgets: budgets, interval: flushInterval,
		pending: map[rowKey]totals{}, spent: map[spendKey]decimal.Decimal{},
	}
}

// Record implements Recorder.
func (r *recorder) Record(rec Record) {
	add := totals{
		application: rec.ApplicationID, requests: 1,
		tokensIn: int64(rec.TokensIn), tokensOut: int64(rec.TokensOut), cost: rec.CostUSD,
	}
	switch rec.Decision {
	case DecisionMasked:
		add.masked = 1
	case DecisionKeptLocal:
		add.keptLocal = 1
	case DecisionBlocked:
		add.blocked = 1
	case DecisionRateLimited:
		add.rejected = 1
	}
	now := r.deps.Clock.Now().UTC()
	key := rowKey{
		day:    time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC),
		apiKey: rec.APIKeyID, model: rec.ModelID,
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.pending[key] = r.pending[key].add(add)
	if rec.CostUSD.IsPositive() {
		spent := spendKey{rec.APIKeyID, rec.ApplicationID}
		r.spent[spent] = r.spent[spent].Add(rec.CostUSD)
	}
	r.checkFailed = r.checkFailed || rec.CheckFailed
}

// run flushes at every interval until ctx ends, and then what is left.
func (r *recorder) run(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	spending := time.NewTicker(spendInterval)
	defer spending.Stop()
	for {
		select {
		case <-ticker.C:
			// A flush that has started is not cut off by the end of ctx.
			r.flush(context.WithoutCancel(ctx))
		case <-spending.C:
			r.flushSpend(context.WithoutCancel(ctx))
		case <-ctx.Done():
			r.flushSpend(context.WithoutCancel(ctx))
			r.drain(context.WithoutCancel(ctx))
			return
		}
	}
}

// flushSpend counts the cost of the last seconds against the budgets. What
// cannot be counted, as while Redis is down, is kept for the next time.
func (r *recorder) flushSpend(ctx context.Context) {
	r.mu.Lock()
	spent := r.spent
	r.spent = map[spendKey]decimal.Decimal{}
	r.mu.Unlock()
	if len(spent) == 0 || r.budgets == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, flushTimeout)
	defer cancel()
	for key, cost := range spent {
		if err := r.budgets.spend(ctx, key.apiKey, key.application, cost); err != nil {
			r.mu.Lock()
			r.spent[key] = r.spent[key].Add(cost)
			r.mu.Unlock()
			r.deps.Logger.Warn("budget counters could not be updated and are tried again", slog.String("error", err.Error()))
		}
	}
}

// drain tries until everything is written or the time for shutdown is over.
func (r *recorder) drain(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, drainTimeout)
	defer cancel()
	for !r.flush(ctx) {
		select {
		case <-time.After(drainRetry):
		case <-ctx.Done():
			r.mu.Lock()
			defer r.mu.Unlock()
			requests := int32(0)
			for _, t := range r.pending {
				requests += t.requests
			}
			r.deps.Logger.Error("usage was lost at shutdown", slog.Int("requests", int(requests)))
			return
		}
	}
}

// flush writes what was added up, and reports whether all of it is stored. What
// could not be written is kept for the next flush.
func (r *recorder) flush(ctx context.Context) bool {
	r.mu.Lock()
	rows, checkFailed := r.pending, r.checkFailed
	r.pending, r.checkFailed = map[rowKey]totals{}, false
	r.mu.Unlock()
	if len(rows) == 0 && !checkFailed {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, flushTimeout)
	defer cancel()

	var failed error
	q := dbgen.New(r.deps.DB.Pool)
	for key, t := range rows {
		// After a failure the rest waits, instead of each row timing out.
		if failed != nil {
			break
		}
		err := q.AddDailyUsage(ctx, dbgen.AddDailyUsageParams{
			Day: key.day, ApiKeyID: key.apiKey, ApplicationID: t.application, ModelID: key.model,
			Requests: t.requests, TokensIn: t.tokensIn, TokensOut: t.tokensOut, CostUsd: t.cost,
			Masked: t.masked, KeptLocal: t.keptLocal, Blocked: t.blocked, RateLimited: t.rejected,
		})
		switch {
		case err == nil:
			delete(rows, key)
		case violatesConstraint(err):
			// Such a row can never be written, as when its model was deleted.
			delete(rows, key)
			r.deps.Logger.Error("usage could not be recorded and is dropped",
				slog.Int("requests", int(t.requests)), slog.String("error", err.Error()))
		default:
			failed = fmt.Errorf("usage: add daily usage: %w", err)
		}
	}
	if checkFailed {
		err := service{deps: r.deps}.OpenAlert(ctx, alertCheckFailed, "warning",
			"A privacy check was unavailable, so requests went on partly unchecked", "system", uuid.Nil)
		if err != nil {
			failed = errors.Join(failed, err)
		} else {
			checkFailed = false
		}
	}
	if failed == nil {
		return true
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	for key, t := range rows {
		r.pending[key] = r.pending[key].add(t)
	}
	r.checkFailed = r.checkFailed || checkFailed
	r.deps.Logger.Warn("usage could not be written and is tried again", slog.String("error", failed.Error()))
	return false
}

// violatesConstraint reports an integrity error, class 23 of Postgres.
func violatesConstraint(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && len(pgErr.Code) == 5 && pgErr.Code[:2] == "23"
}
