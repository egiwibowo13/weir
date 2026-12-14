package usage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/go-redis/redis_rate/v10"
	"github.com/google/uuid"

	"github.com/weirhq/weir/internal/modules/apps"
	"github.com/weirhq/weir/internal/platform/cache"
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
	down    atomic.Bool
}

func newLimiter(deps Deps) *limiter {
	l := &limiter{deps: deps}
	if deps.Cache != nil {
		l.rate = redis_rate.NewLimiter(deps.Cache.Redis())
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
		if err != nil {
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
	now := l.deps.Clock.Now()
	key := cache.Key("tpm", "app", applicationID.String(), strconv.FormatInt(now.Unix()/60, 10))
	var total int64
	add := func(n int) error {
		return l.redis(ctx, func(ctx context.Context) error {
			pipe := l.deps.Cache.Redis().TxPipeline()
			count := pipe.IncrBy(ctx, key, int64(n))
			pipe.Expire(ctx, key, tokenTTL)
			_, err := pipe.Exec(ctx)
			total = count.Val()
			return err
		})
	}
	if err := add(tokens); err != nil {
		return TokenVerdict{Verdict: Verdict{OK: true, Unavailable: true}}
	}
	if total > int64(limitPerMin) {
		_ = add(-tokens) // the request is not served; an error is already counted
		return TokenVerdict{Verdict: Verdict{RetryAfter: now.Truncate(time.Minute).Add(time.Minute).Sub(now)}}
	}
	return TokenVerdict{
		Verdict: Verdict{OK: true},
		Settle: func(ctx context.Context, actual int) {
			if actual == tokens {
				return
			}
			// The estimate is replaced in the minute it was counted in.
			ctx = context.WithoutCancel(ctx)
			_ = l.redis(ctx, func(ctx context.Context) error {
				pipe := l.deps.Cache.Redis().TxPipeline()
				pipe.IncrBy(ctx, key, int64(actual-tokens))
				pipe.Expire(ctx, key, tokenTTL)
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
		if !l.down.Swap(true) {
			l.alert(true)
		}
		return fmt.Errorf("usage: rate limit: %w", err)
	}
	if l.down.Swap(false) {
		l.alert(false)
	}
	return nil
}

// alert opens or resolves the redis_down alert without holding up a request.
func (l *limiter) alert(down bool) {
	if down {
		l.deps.Logger.Warn("Redis is unavailable, rate limits are not applied")
	}
	if l.deps.DB == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		alerts := service{deps: l.deps}
		var err error
		if down {
			err = alerts.OpenAlert(ctx, alertRedisDown, "warning", "Redis is unavailable, so rate limits are not applied", "system", uuid.Nil)
		} else {
			err = alerts.ResolveAlerts(ctx, alertRedisDown, uuid.Nil)
		}
		if err != nil {
			l.deps.Logger.Warn("alert could not be recorded", slog.String("error", err.Error()))
		}
	}()
}
