// Package cache owns the Redis client, key prefix and pub/sub. Redis only holds
// state that can be rebuilt from Postgres.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
)

const (
	prefix        = "weir:"
	eventsChannel = prefix + "events"
)

// Event types published on weir:events (plan 8.7).
const (
	EventKeyRevoked      = "key_revoked"
	EventPolicyPublished = "policy_published"
	// EventSettingsChanged has the sender instance as ID, which skips its own.
	EventSettingsChanged = "settings_changed"
)

// Event is a cache invalidation message shared by all instances.
type Event struct {
	Type    string `json:"type"`
	ID      string `json:"id,omitempty"`
	Version int    `json:"version,omitempty"`
}

// Key builds a Redis key with the Weir prefix, for example Key("rl", "key", id).
func Key(parts ...string) string { return prefix + strings.Join(parts, ":") }

// Client is the shared Redis client.
type Client struct {
	rdb    *redis.Client
	errors prometheus.Counter
}

// Open creates the client. It does not wait for the server, because Weir must
// run while Redis is down.
func Open(url string, registry prometheus.Registerer) (*Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		// The parse error can quote parts of the URL, which holds a password.
		return nil, errors.New("cache: invalid Redis URL")
	}
	counter := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "weir_redis_errors_total",
		Help: "Failed Redis connections and commands.",
	})
	if err := registry.Register(counter); err != nil {
		return nil, fmt.Errorf("cache: register metric: %w", err)
	}
	// A deadline on the context then also bounds reading and writing, so that a
	// Redis that hangs does not hold up requests.
	opts.ContextTimeoutEnabled = true
	rdb := redis.NewClient(opts)
	rdb.AddHook(errorHook{counter})
	return &Client{rdb: rdb, errors: counter}, nil
}

// Redis returns the underlying client. Build keys with Key.
func (c *Client) Redis() *redis.Client { return c.rdb }

// Ping checks that Redis answers.
func (c *Client) Ping(ctx context.Context) error {
	if err := c.rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("cache: ping: %w", err)
	}
	return nil
}

// Close closes the client.
func (c *Client) Close() error {
	if err := c.rdb.Close(); err != nil {
		return fmt.Errorf("cache: close: %w", err)
	}
	return nil
}

// Publish sends an event to every instance.
func (c *Client) Publish(ctx context.Context, event Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("cache: encode event: %w", err)
	}
	if err := c.rdb.Publish(ctx, eventsChannel, payload).Err(); err != nil {
		return fmt.Errorf("cache: publish: %w", err)
	}
	return nil
}

// Listen calls handle for every event until ctx ends. It reconnects and
// subscribes again after Redis comes back. Events sent while disconnected are
// lost, so consumers also need a time based refresh (plan 8.7). handle must not
// block.
func (c *Client) Listen(ctx context.Context, handle func(Event)) {
	sub := c.rdb.Subscribe(ctx, eventsChannel)
	defer func() { _ = sub.Close() }()
	messages := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-messages:
			if !ok {
				return
			}
			var event Event
			if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
				c.errors.Inc()
				continue
			}
			handle(event)
		}
	}
}

// errorHook counts failures of dials and commands, including the reconnect
// attempts of subscribers.
type errorHook struct{ counter prometheus.Counter }

func (h errorHook) count(err error) error {
	if err != nil && !errors.Is(err, redis.Nil) && !errors.Is(err, context.Canceled) {
		h.counter.Inc()
	}
	return err
}

func (h errorHook) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := next(ctx, network, addr)
		return conn, h.count(err)
	}
}

func (h errorHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		return h.count(next(ctx, cmd))
	}
}

func (h errorHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		return h.count(next(ctx, cmds))
	}
}
