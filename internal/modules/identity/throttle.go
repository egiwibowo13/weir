package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
)

const (
	maxFailures  = 5
	lockDuration = 15 * time.Minute
	redisTimeout = 500 * time.Millisecond
	pruneAbove   = 10_000
)

// countScript counts an attempt. The window starts at the first attempt and the
// lock starts at the last allowed one. Later attempts do not extend it, so an
// attacker cannot keep an admin locked out forever by repeating.
var countScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 or n == tonumber(ARGV[1]) then redis.call('PEXPIRE', KEYS[1], ARGV[2]) end
return {n, redis.call('PTTL', KEYS[1])}`)

type attempts struct {
	count   int
	expires time.Time
}

// throttle limits sign in attempts per email. Redis shares the count between
// instances. The count in memory still applies while Redis is down.
type throttle struct {
	cache *cache.Client // may be nil
	clock clock.Clock

	mu    sync.Mutex
	local map[string]attempts
}

func newThrottle(c *cache.Client, clk clock.Clock) *throttle {
	return &throttle{cache: c, clock: clk, local: map[string]attempts{}}
}

// key hashes the email so addresses are not stored in Redis.
func throttleKey(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(email)))
	return cache.Key("login", hex.EncodeToString(sum[:]))
}

// attempt counts a sign in attempt and reports whether it must be refused.
func (t *throttle) attempt(ctx context.Context, email string) (retryAfter time.Duration, locked bool) {
	key := throttleKey(email)
	retryAfter, locked = t.attemptLocal(key)
	if t.cache == nil {
		return retryAfter, locked
	}
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	result, err := countScript.Run(ctx, t.cache.Redis(), []string{key}, maxFailures, lockDuration.Milliseconds()).Int64Slice()
	if err == nil && len(result) == 2 && result[0] > maxFailures {
		return max(retryAfter, time.Duration(result[1])*time.Millisecond), true
	}
	return retryAfter, locked
}

func (t *throttle) attemptLocal(key string) (time.Duration, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock.Now()
	if len(t.local) > pruneAbove {
		for k, a := range t.local {
			if !a.expires.After(now) {
				delete(t.local, k)
			}
		}
	}
	a := t.local[key]
	if !a.expires.After(now) {
		a = attempts{}
	}
	a.count++
	if a.count == 1 || a.count == maxFailures {
		a.expires = now.Add(lockDuration)
	}
	t.local[key] = a
	return a.expires.Sub(now), a.count > maxFailures
}

// reset forgets the attempts after a successful sign in.
func (t *throttle) reset(ctx context.Context, email string) {
	key := throttleKey(email)
	t.mu.Lock()
	delete(t.local, key)
	t.mu.Unlock()
	if t.cache == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	_ = t.cache.Redis().Del(ctx, key).Err() // the key expires on its own
}
