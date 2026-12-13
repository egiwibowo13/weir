package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/weirhq/weir/internal/modules/catalog/providers"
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
	Fallback *ModelTarget // used from T37 on
	// Timeout applies to each attempt. For a stream it limits the wait for the
	// first chunk and then the gap between chunks, not the total length.
	Timeout    time.Duration
	MaxRetries int

	wait func(context.Context, time.Duration) error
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

	Adapter providers.Provider
}

// Chat calls the primary model, retrying server errors and timeouts.
func (t *Target) Chat(ctx context.Context, req providers.ChatRequest) (*providers.ChatResponse, error) {
	req.Model = t.Primary.ProviderModel
	return retry(ctx, t, func(ctx context.Context) (*providers.ChatResponse, error) {
		ctx, cancel := context.WithTimeoutCause(ctx, t.Timeout, ErrUpstreamTimeout)
		defer cancel()
		res, err := t.Primary.Adapter.Chat(ctx, req)
		return res, timedOut(ctx, err)
	})
}

// Embeddings calls the primary model, retrying server errors and timeouts.
func (t *Target) Embeddings(ctx context.Context, req providers.EmbeddingsRequest) (*providers.EmbeddingsResponse, error) {
	req.Model = t.Primary.ProviderModel
	return retry(ctx, t, func(ctx context.Context) (*providers.EmbeddingsResponse, error) {
		ctx, cancel := context.WithTimeoutCause(ctx, t.Timeout, ErrUpstreamTimeout)
		defer cancel()
		res, err := t.Primary.Adapter.Embeddings(ctx, req)
		return res, timedOut(ctx, err)
	})
}

// ChatStream opens a stream and reads its first chunk, so failures can still be
// retried. After that nothing is retried, as the caller has seen output.
func (t *Target) ChatStream(ctx context.Context, req providers.ChatRequest) (providers.ChatStream, error) {
	req.Model = t.Primary.ProviderModel
	return retry(ctx, t, func(ctx context.Context) (providers.ChatStream, error) {
		ctx, cancel := context.WithCancelCause(ctx)
		s := &stream{ctx: ctx, cancel: cancel, timeout: t.Timeout}
		s.timer = time.AfterFunc(t.Timeout, func() { cancel(ErrUpstreamTimeout) })

		inner, err := t.Primary.Adapter.ChatStream(ctx, req)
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
