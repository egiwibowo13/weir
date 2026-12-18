package usage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/usage/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/cache"
)

// Budgets are checked against a counter in Redis that all instances share (plan
// 8.7). The counter is only a fast copy: when it is gone, it is built again from
// usage_daily. Without Redis requests go through.

const (
	counterTTL = 40 * 24 * time.Hour
	// budgetsTTL is how long the budgets are kept in memory. A change made on
	// another instance shows after this time.
	budgetsTTL = 10 * time.Second
	zoneTTL    = time.Minute

	alertBudgetThreshold = "budget_threshold"
	alertBudgetExhausted = "budget_exhausted"

	periodLayout = "2006-01-02"
)

// Zoner gives the timezone of the organization, in which budgets reset.
type Zoner interface {
	Timezone(ctx context.Context) (string, error)
}

type budgetKey struct {
	scope string
	id    uuid.UUID
}

type budgetConfig struct {
	limit    decimal.Decimal
	resetDay int
	alertPct int
	action   string
}

type alertKey struct {
	budget budgetKey
	period string
	kind   string
}

type budgetEngine struct {
	deps Deps
	l    *limiter

	mu       sync.Mutex
	loaded   time.Time
	budgets  map[budgetKey]budgetConfig
	zone     *time.Location
	zoneAt   time.Time
	alerted  map[alertKey]bool
	periodOf map[budgetKey]string
}

func newBudgetEngine(deps Deps, l *limiter) *budgetEngine {
	return &budgetEngine{deps: deps, l: l, alerted: map[alertKey]bool{}, periodOf: map[budgetKey]string{}}
}

// periodStart is the first day of the period that now is in. It is a date,
// held as midnight UTC, like the days of usage_daily.
func periodStart(now time.Time, resetDay int, loc *time.Location) time.Time {
	year, month, day := now.In(loc).Date()
	if day < resetDay {
		month--
	}
	return time.Date(year, month, resetDay, 0, 0, 0, 0, time.UTC)
}

func (e *budgetEngine) invalidate() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.loaded = time.Time{}
}

// all returns the budgets, from memory when they were read recently.
func (e *budgetEngine) all(ctx context.Context) (map[budgetKey]budgetConfig, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.deps.Clock.Now()
	if e.budgets != nil && now.Sub(e.loaded) < budgetsTTL {
		return e.budgets, nil
	}
	if e.deps.DB == nil {
		return nil, nil
	}
	rows, err := dbgen.New(e.deps.DB.Pool).ListBudgets(ctx)
	if err != nil {
		return nil, fmt.Errorf("usage: list budgets: %w", err)
	}
	out := make(map[budgetKey]budgetConfig, len(rows))
	for _, b := range rows {
		out[budgetKey{b.Scope, b.ScopeID}] = budgetConfig{
			limit: b.MonthlyLimitUsd, resetDay: int(b.ResetDay), alertPct: int(b.AlertPct), action: string(b.OnExhaust),
		}
	}
	e.budgets, e.loaded = out, now
	return out, nil
}

func (e *budgetEngine) location(ctx context.Context) *time.Location {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.deps.Clock.Now()
	if e.zone != nil && now.Sub(e.zoneAt) < zoneTTL {
		return e.zone
	}
	loc := time.UTC
	if e.deps.Zoner != nil {
		if name, err := e.deps.Zoner.Timezone(ctx); err == nil {
			if l, err := time.LoadLocation(name); err == nil {
				loc = l
			}
		}
	}
	e.zone, e.zoneAt = loc, now
	return loc
}

// period names the current period of a budget by its first day.
func (e *budgetEngine) period(ctx context.Context, cfg budgetConfig) (key string, start time.Time) {
	start = periodStart(e.deps.Clock.Now(), cfg.resetDay, e.location(ctx))
	return start.Format(periodLayout), start
}

// Check implements Budgets.
func (e *budgetEngine) Check(ctx context.Context, p apps.Principal) BudgetVerdict {
	budgets, err := e.all(ctx)
	if err != nil {
		e.deps.Logger.WarnContext(ctx, "budgets could not be read, requests go on", slog.String("error", err.Error()))
		return BudgetVerdict{Unavailable: true}
	}
	var verdict BudgetVerdict
	for _, scope := range []budgetKey{{ScopeAPIKey, p.APIKeyID}, {ScopeApplication, p.ApplicationID}} {
		cfg, ok := budgets[scope]
		if !ok {
			continue
		}
		period, _ := e.period(ctx, cfg)
		spent, err := e.Get(ctx, scope.scope, scope.id.String(), period)
		if err != nil {
			if ctx.Err() == nil {
				verdict.Unavailable = true
			}
			continue
		}
		if spent.LessThan(cfg.limit) {
			continue
		}
		switch cfg.action {
		case OnExhaustBlock:
			verdict.Action = OnExhaustBlock
			return verdict
		case OnExhaustLocal:
			verdict.Action = OnExhaustLocal
		}
	}
	return verdict
}

// spend counts the cost of requests of a key and its application.
func (e *budgetEngine) spend(ctx context.Context, keyID, applicationID uuid.UUID, cost decimal.Decimal) error {
	budgets, err := e.all(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, scope := range []budgetKey{{ScopeAPIKey, keyID}, {ScopeApplication, applicationID}} {
		cfg, ok := budgets[scope]
		if !ok {
			continue
		}
		period, _ := e.period(ctx, cfg)
		total, err := e.Add(ctx, scope.scope, scope.id.String(), period, cost)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		e.alert(ctx, scope, cfg, period, total)
	}
	return failed
}

// alert opens the alerts of a budget that reached its threshold or limit. An
// alert is opened once for a period by an instance, and the opening itself does
// not repeat while one is open.
func (e *budgetEngine) alert(ctx context.Context, scope budgetKey, cfg budgetConfig, period string, total decimal.Decimal) {
	e.mu.Lock()
	if previous := e.periodOf[scope]; previous != "" && previous != period {
		for k := range e.alerted {
			if k.budget == scope {
				delete(e.alerted, k)
			}
		}
		e.mu.Unlock()
		e.resolve(ctx, scope)
		e.mu.Lock()
	}
	e.periodOf[scope] = period
	e.mu.Unlock()

	hundred := decimal.NewFromInt(100)
	for _, a := range []struct {
		kind, severity, message string
		reached                 bool
	}{
		{alertBudgetThreshold, "warning", fmt.Sprintf("A budget reached %d%% of its monthly limit", cfg.alertPct),
			total.Mul(hundred).GreaterThanOrEqual(cfg.limit.Mul(decimal.NewFromInt(int64(cfg.alertPct))))},
		{alertBudgetExhausted, "critical", "A budget is spent", total.GreaterThanOrEqual(cfg.limit)},
	} {
		key := alertKey{scope, period, a.kind}
		e.mu.Lock()
		done := e.alerted[key]
		e.mu.Unlock()
		if !a.reached || done {
			continue
		}
		err := service{deps: e.deps}.OpenAlert(ctx, a.kind, a.severity, a.message, scope.scope, scope.id)
		if err != nil {
			e.deps.Logger.WarnContext(ctx, "budget alert could not be recorded", slog.String("error", err.Error()))
			continue
		}
		e.mu.Lock()
		e.alerted[key] = true
		e.mu.Unlock()
	}
}

// resolve closes the open alerts of a budget.
func (e *budgetEngine) resolve(ctx context.Context, scope budgetKey) {
	for _, kind := range []string{alertBudgetThreshold, alertBudgetExhausted} {
		if err := (service{deps: e.deps}).ResolveAlerts(ctx, kind, scope.id); err != nil {
			e.deps.Logger.WarnContext(ctx, "budget alert could not be resolved", slog.String("error", err.Error()))
		}
	}
}

// forget drops what is remembered of a budget that was changed or removed, and
// closes its alerts.
func (e *budgetEngine) forget(ctx context.Context, scope budgetKey) {
	e.mu.Lock()
	for k := range e.alerted {
		if k.budget == scope {
			delete(e.alerted, k)
		}
	}
	delete(e.periodOf, scope)
	e.loaded = time.Time{}
	e.mu.Unlock()
	e.resolve(ctx, scope)
}

// counterKey is the Redis key of a counter (plan 8.7).
func counterKey(scope, scopeID, periodKey string) string {
	return cache.Key("budget", scope, scopeID, periodKey)
}

// addIfThere adds to a counter that exists, and says nothing for one that does
// not, so that a new counter starts from the stored usage.
var addIfThere = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then
  local total = redis.call('INCRBYFLOAT', KEYS[1], ARGV[1])
  redis.call('EXPIRE', KEYS[1], ARGV[2])
  return total
end
return false`)

// command runs one Redis command that answers with text. A key that is not
// there is a miss, not a failure of Redis.
func (e *budgetEngine) command(ctx context.Context, run func(context.Context, *redis.Client) (string, error)) (raw string, miss bool, err error) {
	err = e.l.redis(ctx, func(ctx context.Context) error {
		var err error
		raw, err = run(ctx, e.deps.Cache.Redis())
		if errors.Is(err, redis.Nil) {
			miss = true
			return nil
		}
		return err
	})
	return raw, miss, err
}

// Add implements BudgetCounter.
func (e *budgetEngine) Add(ctx context.Context, scope, scopeID, periodKey string, usd decimal.Decimal) (decimal.Decimal, error) {
	key := counterKey(scope, scopeID, periodKey)
	ttl := int(counterTTL.Seconds())
	add := func() (string, bool, error) {
		return e.command(ctx, func(ctx context.Context, c *redis.Client) (string, error) {
			return addIfThere.Run(ctx, c, []string{key}, usd.String(), ttl).Text()
		})
	}
	raw, miss, err := add()
	if err == nil && miss {
		if err = e.seed(ctx, scope, scopeID, periodKey); err == nil {
			raw, miss, err = add()
		}
	}
	if err == nil && miss {
		err = errors.New("counter is gone again")
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("usage: add to budget counter: %w", err)
	}
	return parseTotal(raw)
}

// Get implements BudgetCounter.
func (e *budgetEngine) Get(ctx context.Context, scope, scopeID, periodKey string) (decimal.Decimal, error) {
	key := counterKey(scope, scopeID, periodKey)
	get := func() (string, bool, error) {
		return e.command(ctx, func(ctx context.Context, c *redis.Client) (string, error) {
			return c.Get(ctx, key).Result()
		})
	}
	raw, miss, err := get()
	if err == nil && miss {
		if err = e.seed(ctx, scope, scopeID, periodKey); err == nil {
			raw, miss, err = get()
		}
	}
	if err == nil && miss {
		err = errors.New("counter is gone again")
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("usage: read budget counter: %w", err)
	}
	return parseTotal(raw)
}

func parseTotal(raw string) (decimal.Decimal, error) {
	total, err := decimal.NewFromString(raw)
	if err != nil {
		return decimal.Zero, fmt.Errorf("usage: budget counter holds no amount: %w", err)
	}
	return total, nil
}

// seed builds a missing counter from the usage that is stored. It never
// overwrites a counter that another instance made in the meantime.
func (e *budgetEngine) seed(ctx context.Context, scope, scopeID, periodKey string) error {
	if e.l.rate == nil {
		return errNoRedis
	}
	spent, err := e.stored(ctx, scope, scopeID, periodKey)
	if err != nil {
		return err
	}
	key := counterKey(scope, scopeID, periodKey)
	return e.l.redis(ctx, func(ctx context.Context) error {
		return e.deps.Cache.Redis().SetNX(ctx, key, spent.String(), counterTTL).Err()
	})
}

// stored adds up the cost in usage_daily since the first day of the period.
func (e *budgetEngine) stored(ctx context.Context, scope, scopeID, periodKey string) (decimal.Decimal, error) {
	if e.deps.DB == nil {
		return decimal.Zero, nil
	}
	since, err := time.Parse(periodLayout, periodKey)
	if err != nil {
		return decimal.Zero, fmt.Errorf("usage: period %q: %w", periodKey, err)
	}
	id, err := uuid.Parse(scopeID)
	if err != nil {
		return decimal.Zero, fmt.Errorf("usage: budget scope: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	q := dbgen.New(e.deps.DB.Pool)
	var spent decimal.Decimal
	if scope == ScopeAPIKey {
		spent, err = q.SpentByKey(ctx, dbgen.SpentByKeyParams{ApiKeyID: id, Since: since})
	} else {
		spent, err = q.SpentByApplication(ctx, dbgen.SpentByApplicationParams{ApplicationID: id, Since: since})
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("usage: stored cost: %w", err)
	}
	return spent, nil
}

// state returns a budget and its spending, from the database when Redis does
// not answer.
func (e *budgetEngine) state(ctx context.Context, scope budgetKey, cfg budgetConfig) (BudgetState, error) {
	period, _ := e.period(ctx, cfg)
	spent, err := e.Get(ctx, scope.scope, scope.id.String(), period)
	if err != nil {
		if spent, err = e.stored(ctx, scope.scope, scope.id.String(), period); err != nil {
			return BudgetState{}, err
		}
	}
	return BudgetState{MonthlyLimit: cfg.limit, Spent: spent, AlertPct: cfg.alertPct}, nil
}
