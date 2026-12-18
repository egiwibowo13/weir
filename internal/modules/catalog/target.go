package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
)

const backoffBase = 200 * time.Millisecond

// ErrRouteNotFound is returned for a name that is neither a usable route nor a
// usable model.
var ErrRouteNotFound = errors.New("catalog: route not found")

// ErrUpstreamTimeout is returned when the provider does not answer in time.
var ErrUpstreamTimeout = errors.New("catalog: provider timed out")

// Target is where a request for one name goes.
type Target struct {
	// Name is the route name, or the model slug for a direct model request.
	Name     string
	Primary  ModelTarget
	Fallback *ModelTarget
	// FallbackAllowed says whether the fallback may receive this request, which
	// depends on its data class. Without it the fallback is never used.
	FallbackAllowed func(ModelTarget) bool
	// Timeout applies to each attempt. For a stream it limits the wait for the
	// first chunk and then the gap between chunks, not the total length.
	Timeout    time.Duration
	MaxRetries int

	wait func(context.Context, time.Duration) error
	used *ModelTarget
}

// ModelTarget is a model together with its provider.
type ModelTarget struct {
	ModelID       uuid.UUID
	Slug          string
	ProviderModel string
	DisplayName   string
	MaxClass      string
	PriceIn       *decimal.Decimal // per million tokens, nil when unknown
	PriceOut      *decimal.Decimal

	ProviderID    uuid.UUID
	ProviderSlug  string
	ProviderKind  string
	Location      string
	ZeroRetention string
	TrainingUse   string

	// Down is set when the health check marked the provider down.
	Down bool

	Adapter providers.Provider
}

// Chat calls the primary model, retrying server errors and timeouts. When that
// fails, or the primary is down, it tries the fallback if it may take the
// request.
func (t *Target) Chat(ctx context.Context, req providers.ChatRequest) (*providers.ChatResponse, error) {
	return call(ctx, t, func(ctx context.Context, m ModelTarget) (*providers.ChatResponse, error) {
		req.Model = m.ProviderModel
		ctx, cancel := context.WithTimeoutCause(ctx, t.Timeout, ErrUpstreamTimeout)
		defer cancel()
		res, err := m.Adapter.Chat(ctx, req)
		return res, timedOut(ctx, err)
	})
}

// Embeddings calls the primary model, retrying server errors and timeouts, and
// then the fallback.
func (t *Target) Embeddings(ctx context.Context, req providers.EmbeddingsRequest) (*providers.EmbeddingsResponse, error) {
	return call(ctx, t, func(ctx context.Context, m ModelTarget) (*providers.EmbeddingsResponse, error) {
		req.Model = m.ProviderModel
		ctx, cancel := context.WithTimeoutCause(ctx, t.Timeout, ErrUpstreamTimeout)
		defer cancel()
		res, err := m.Adapter.Embeddings(ctx, req)
		return res, timedOut(ctx, err)
	})
}

// ChatStream opens a stream and reads its first chunk, so failures can still be
// retried or sent to the fallback. After that nothing is retried, as the caller
// has seen output.
func (t *Target) ChatStream(ctx context.Context, req providers.ChatRequest) (providers.ChatStream, error) {
	return call(ctx, t, func(ctx context.Context, m ModelTarget) (providers.ChatStream, error) {
		req.Model = m.ProviderModel
		ctx, cancel := context.WithCancelCause(ctx)
		s := &stream{ctx: ctx, cancel: cancel, timeout: t.Timeout}
		s.timer = time.AfterFunc(t.Timeout, func() { cancel(ErrUpstreamTimeout) })

		inner, err := m.Adapter.ChatStream(ctx, req)
		if err == nil {
			s.inner = inner
			s.first, s.firstErr = inner.Next()
			if s.firstErr != nil && !errors.Is(s.firstErr, io.EOF) {
				err = s.firstErr
				_ = inner.Close() // the read error is what matters
			}
		}
		s.timer.Stop()
		if err != nil {
			err = timedOut(ctx, err)
			cancel(nil)
			return nil, err
		}
		s.hasFirst = true
		return s, nil
	})
}

// Used is the model that answered the last call, or the primary when none has.
func (t *Target) Used() ModelTarget {
	if t.used != nil {
		return *t.used
	}
	return t.Primary
}

// UsedFallback reports that the last call was answered by the fallback.
func (t *Target) UsedFallback() bool {
	return t.used != nil && t.Fallback != nil && t.used == t.Fallback
}

// fallback is the model to turn to, nil when there is none or it may not take
// the request.
func (t *Target) fallback() *ModelTarget {
	if t.Fallback == nil || t.FallbackAllowed == nil || !t.FallbackAllowed(*t.Fallback) {
		return nil
	}
	return t.Fallback
}

// call tries the primary, then the fallback. A primary that is down is skipped.
func call[T any](ctx context.Context, t *Target, attempt func(context.Context, ModelTarget) (T, error)) (T, error) {
	try := func(m *ModelTarget) (T, error) {
		out, err := retry(ctx, t, func(ctx context.Context) (T, error) { return attempt(ctx, *m) })
		if err == nil {
			t.used = m
		}
		return out, err
	}
	fb := t.fallback()
	if fb != nil && t.Primary.Down {
		return try(fb)
	}
	out, err := try(&t.Primary)
	if err == nil || fb == nil || ctx.Err() != nil || !failover(err) {
		return out, err
	}
	return try(fb)
}

// failover reports failures of the provider itself, which another model may
// not share. Errors caused by the request would fail there too.
func failover(err error) bool {
	var upstream *providers.UpstreamError
	if errors.As(err, &upstream) && upstream.Status == http.StatusTooManyRequests {
		return true
	}
	return retryable(err)
}

// stream enforces the timeout between chunks.
type stream struct {
	ctx     context.Context
	cancel  context.CancelCauseFunc
	timer   *time.Timer
	timeout time.Duration
	inner   providers.ChatStream

	hasFirst bool
	first    *providers.ChatChunk
	firstErr error
}

// Next implements providers.ChatStream. The timer only runs while waiting for
// the provider, so a slow client does not count against it.
func (s *stream) Next() (*providers.ChatChunk, error) {
	if s.hasFirst {
		s.hasFirst = false
		return s.first, s.firstErr
	}
	s.timer.Reset(s.timeout)
	chunk, err := s.inner.Next()
	s.timer.Stop()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, timedOut(s.ctx, err)
	}
	return chunk, err //nolint:wrapcheck // io.EOF must stay unwrapped
}

// Close implements providers.ChatStream.
func (s *stream) Close() error {
	s.timer.Stop()
	err := s.inner.Close()
	s.cancel(nil)
	if err != nil {
		return fmt.Errorf("catalog: %w", err)
	}
	return nil
}

// timedOut marks errors caused by the attempt deadline.
func timedOut(ctx context.Context, err error) error {
	if err != nil && errors.Is(context.Cause(ctx), ErrUpstreamTimeout) {
		return fmt.Errorf("%w: %w", ErrUpstreamTimeout, err)
	}
	return err
}

// retryable reports server errors and timeouts (plan 8.6). Other failures,
// including client errors, would fail the same way again.
func retryable(err error) bool {
	var upstream *providers.UpstreamError
	if errors.As(err, &upstream) {
		return upstream.Status >= 500
	}
	var netErr net.Error
	return errors.Is(err, ErrUpstreamTimeout) || (errors.As(err, &netErr) && netErr.Timeout())
}

// retry runs attempt up to 1+MaxRetries times, waiting 200 ms x 2^n between.
func retry[T any](ctx context.Context, t *Target, attempt func(context.Context) (T, error)) (T, error) {
	var zero T
	for n := 0; ; n++ {
		out, err := attempt(ctx)
		if err == nil {
			return out, nil
		}
		if n >= t.MaxRetries || ctx.Err() != nil || !retryable(err) {
			return zero, fmt.Errorf("catalog: %s: %w", t.Name, err)
		}
		if waitErr := t.wait(ctx, backoffBase<<n); waitErr != nil {
			return zero, fmt.Errorf("catalog: %s: %w", t.Name, waitErr)
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
