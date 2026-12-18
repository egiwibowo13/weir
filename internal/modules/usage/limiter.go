package usage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-redis/redis_rate/v10"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/platform/cache"
)

// Rate limits live in Redis, so that all instances share them (plan 8.7). They
// are no privacy control: without Redis requests go through.

const (
	// redisTimeout keeps a slow or missing Redis from delaying requests, and
	// after a failure it is left alone for retryRedis.
	redisTimeout = 200 * time.Millisecond
	retryRedis   = time.Second
	// tokenTTL keeps a minute counter long enough to be corrected.
	tokenTTL = 2 * time.Minute

	alertRedisDown = "redis_down"
)

var errNoRedis = errors.New("usage: Redis is unavailable")

type limiter struct {
	deps Deps
	rate *redis_rate.Limiter

	retryAt atomic.Int64 // unix nanoseconds, while Redis is left alone

	// What was last seen of Redis, and what the redis_down alert says. One
	// goroutine at a time brings the alert up to date.
	state, alerted atomic.Int32
	alertedAt      atomic.Int64
	alerting       atomic.Bool
}

// States of Redis. Unknown makes the first answer resolve an alert that was
// left open before a restart.
const (
	redisUnknown int32 = iota
	redisUp
	redisDown
)

const (
	// reassert reopens the alert of an outage that another instance, which
	// reaches Redis, has resolved.
	reassert      = 30 * time.Second
	alertAttempts = 5
)

// takeTokens counts and undoes in one step, so that a refused request never
// shows in the counter.
var takeTokens = redis.NewScript(`
local total = redis.call('INCRBY', KEYS[1], ARGV[1])
redis.call('EXPIRE', KEYS[1], ARGV[3])
if total > tonumber(ARGV[2]) then
  redis.call('DECRBY', KEYS[1], ARGV[1])
  return 0
end
return 1`)

// plainKeys removes the prefix that redis_rate puts in front of its keys, so
// that they start with "weir:" like all others (plan 8.7).
type plainKeys struct{ *redis.Client }

func plain(keys []string) []string {
	out := make([]string, len(keys))
	for i, key := range keys {
		out[i] = strings.TrimPrefix(key, "rate:")
	}
	return out
}

func (p plainKeys) Eval(ctx context.Context, script string, keys []string, args ...any) *redis.Cmd {
	return p.Client.Eval(ctx, script, plain(keys), args...)
}

func (p plainKeys) EvalSha(ctx context.Context, sha string, keys []string, args ...any) *redis.Cmd {
	return p.Client.EvalSha(ctx, sha, plain(keys), args...)
}

func (p plainKeys) EvalRO(ctx context.Context, script string, keys []string, args ...any) *redis.Cmd {
	return p.Client.EvalRO(ctx, script, plain(keys), args...)
}

func (p plainKeys) EvalShaRO(ctx context.Context, sha string, keys []string, args ...any) *redis.Cmd {
	return p.Client.EvalShaRO(ctx, sha, plain(keys), args...)
}

func (p plainKeys) Del(ctx context.Context, keys ...string) *redis.IntCmd {
	return p.Client.Del(ctx, plain(keys)...)
}

func newLimiter(deps Deps) *limiter {
	l := &limiter{deps: deps}
	if deps.Cache != nil {
		l.rate = redis_rate.NewLimiter(plainKeys{deps.Cache.Redis()})
	}
	return l
}

// AllowRequest implements Limiter.
func (l *limiter) AllowRequest(ctx context.Context, p apps.Principal) Verdict {
	verdict := Verdict{OK: true}
	// The key first, then the application (plan 8.6).
	for _, limit := range []struct {
		key    string
		perMin *int32
	}{
		{cache.Key("rl", "key", p.APIKeyID.String()), p.KeyRPMLimit},
		{cache.Key("rl", "app", p.ApplicationID.String()), p.AppRPMLimit},
	} {
		if limit.perMin == nil {
			continue
		}
		ok, retryAfter, err := l.Allow(ctx, limit.key, int(*limit.perMin))
		if err != nil && ctx.Err() == nil {
			verdict.Unavailable = true
		}
		if !ok {
			return Verdict{RetryAfter: retryAfter, Unavailable: verdict.Unavailable}
		}
	}
	return verdict
}

// Allow implements Limiter. With an error, ok is true.
func (l *limiter) Allow(ctx context.Context, key string, limitPerMin int) (ok bool, retryAfter time.Duration, err error) {
	var result *redis_rate.Result
	err = l.redis(ctx, func(ctx context.Context) (err error) {
		result, err = l.rate.Allow(ctx, key, redis_rate.PerMinute(limitPerMin))
		return err
	})
	if err != nil {
		return true, 0, err
	}
	if result.Allowed > 0 {
		return true, 0, nil
	}
	return false, result.RetryAfter, nil
}

// TakeTokens implements Limiter.
func (l *limiter) TakeTokens(ctx context.Context, applicationID uuid.UUID, tokens, limitPerMin int) TokenVerdict {
	minute := func(at time.Time) string {
		return cache.Key("tpm", "app", applicationID.String(), strconv.FormatInt(at.Unix()/60, 10))
	}
	now := l.deps.Clock.Now()
	key := minute(now)
	ttl := int(tokenTTL.Seconds())
	var taken int
	err := l.redis(ctx, func(ctx context.Context) (err error) {
		taken, err = takeTokens.Run(ctx, l.deps.Cache.Redis(), []string{key}, tokens, limitPerMin, ttl).Int()
		return err
	})
	if err != nil {
		return TokenVerdict{Verdict: Verdict{OK: true, Unavailable: ctx.Err() == nil}}
	}
	if taken == 0 {
		return TokenVerdict{Verdict: Verdict{RetryAfter: now.Truncate(time.Minute).Add(time.Minute).Sub(now)}}
	}
	return TokenVerdict{
		Verdict: Verdict{OK: true},
		Settle: func(ctx context.Context, actual int) {
			if actual == tokens {
				return
			}
			// The estimate is corrected in the minute it was counted in. What
			// was used beyond it after that minute counts now, as nothing reads
			// an old minute.
			at := key
			if actual > tokens {
				at = minute(l.deps.Clock.Now())
			}
			ctx = context.WithoutCancel(ctx)
			_ = l.redis(ctx, func(ctx context.Context) error {
				pipe := l.deps.Cache.Redis().TxPipeline()
				pipe.IncrBy(ctx, at, int64(actual-tokens))
				pipe.Expire(ctx, at, tokenTTL)
				_, err := pipe.Exec(ctx)
				return err
			})
		},
	}
}

// redis runs one command with a short time limit, and notes whether Redis
// answers. Errors are counted by the cache client.
func (l *limiter) redis(ctx context.Context, command func(context.Context) error) error {
	if l.rate == nil || l.deps.Clock.Now().UnixNano() < l.retryAt.Load() {
		return errNoRedis
	}
	limited, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	if err := command(limited); err != nil {
		if ctx.Err() != nil {
			return err // the caller left, which says nothing about Redis
		}
		l.retryAt.Store(l.deps.Clock.Now().Add(retryRedis).UnixNano())
		l.see(redisDown)
		return fmt.Errorf("usage: rate limit: %w", err)
	}
	l.see(redisUp)
	return nil
}

// see notes what Redis did and has the alert follow, without holding up the
// request.
func (l *limiter) see(state int32) {
	if l.state.Swap(state) != redisDown && state == redisDown {
		l.deps.Logger.Warn("Redis is unavailable, rate limits are not applied")
	}
	if l.deps.DB == nil {
		return
	}
	stale := state == redisDown && l.deps.Clock.Now().UnixNano()-l.alertedAt.Load() > int64(reassert)
	if (l.alerted.Load() != state || stale) && l.alerting.CompareAndSwap(false, true) {
		go l.writeAlert()
	}
}

// writeAlert makes the alert say what was seen last. After failures it gives up,
// and the next command starts it again.
func (l *limiter) writeAlert() {
	defer l.alerting.Store(false)
	for attempt := 0; attempt < alertAttempts; {
		state := l.state.Load()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		alerts := service{deps: l.deps}
		var err error
		if state == redisDown {
			err = alerts.OpenAlert(ctx, alertRedisDown, "warning", "Redis is unavailable, so rate limits are not applied", "system", uuid.Nil)
		} else {
			err = alerts.ResolveAlerts(ctx, alertRedisDown, uuid.Nil)
		}
		cancel()
		if err != nil {
			attempt++
			l.deps.Logger.Warn("alert could not be recorded", slog.String("error", err.Error()))
			time.Sleep(time.Second)
			continue
		}
		l.alerted.Store(state)
		l.alertedAt.Store(l.deps.Clock.Now().UnixNano())
		if l.state.Load() == state {
			return
		}
	}
}
