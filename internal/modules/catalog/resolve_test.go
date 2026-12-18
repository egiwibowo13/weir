package catalog

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

const answer = `{"id":"r","object":"chat.completion","created":1,"model":"m","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"hi"}}]}`

const chunkData = `data: {"id":"r","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"content":"a"},"finish_reason":null}]}` + "\n\n"

// fake builds a target whose provider runs handler. Backoffs are recorded
// instead of slept.
func fake(t *testing.T, retries int, timeout time.Duration, handler http.HandlerFunc) (*Target, *[]time.Duration) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	adapter, err := providers.NewOpenAI(providers.OpenAIConfig{Kind: providers.KindOpenAICompatible, BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	var waits []time.Duration
	return &Target{
		Name: "chat", Primary: ModelTarget{ProviderModel: "m1", Adapter: adapter}, Timeout: timeout, MaxRetries: retries,
		wait: func(_ context.Context, d time.Duration) error {
			waits = append(waits, d)
			return nil
		},
	}, &waits
}

// stall keeps a request open until the client gives up.
func stall(r *http.Request) {
	select {
	case <-r.Context().Done():
	case <-time.After(10 * time.Second):
	}
}

func TestRetryOnlyServerErrors(t *testing.T) {
	for _, tt := range []struct {
		status, retries, calls int
	}{
		{500, 2, 3}, {503, 1, 2}, {502, 0, 1}, {400, 2, 1}, {401, 2, 1}, {404, 2, 1}, {429, 2, 1},
	} {
		var calls atomic.Int32
		target, waits := fake(t, tt.retries, time.Second, func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(tt.status)
		})
		_, err := target.Chat(context.Background(), providers.ChatRequest{})
		var upstream *providers.UpstreamError
		if !errors.As(err, &upstream) || upstream.Status != tt.status || int(calls.Load()) != tt.calls {
			t.Errorf("status %d: %d calls, err %v", tt.status, calls.Load(), err)
		}
		want := []time.Duration{200 * time.Millisecond, 400 * time.Millisecond}[:tt.calls-1]
		if !slices.Equal(*waits, want) {
			t.Errorf("status %d: waits %v, want %v", tt.status, *waits, want)
		}
	}
}

func TestRecoversAfterRetryWithProviderModel(t *testing.T) {
	var calls atomic.Int32
	target, _ := fake(t, 2, time.Second, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"model":"m1"`) {
			t.Errorf("body %s", body)
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(500)
			return
		}
		_, _ = io.WriteString(w, answer)
	})
	if _, err := target.Chat(context.Background(), providers.ChatRequest{Model: "chat"}); err != nil || calls.Load() != 2 {
		t.Errorf("calls %d, err %v", calls.Load(), err)
	}
}

func TestTimeoutPerAttempt(t *testing.T) {
	var calls atomic.Int32
	target, _ := fake(t, 1, 50*time.Millisecond, func(_ http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		stall(r)
	})
	start := time.Now()
	_, chatErr := target.Chat(context.Background(), providers.ChatRequest{})
	_, embedErr := target.Embeddings(context.Background(), providers.EmbeddingsRequest{})
	_, streamErr := target.ChatStream(context.Background(), providers.ChatRequest{})
	for name, err := range map[string]error{"chat": chatErr, "embeddings": embedErr, "stream": streamErr} {
		if !errors.Is(err, ErrUpstreamTimeout) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if calls.Load() != 6 || time.Since(start) > 3*time.Second {
		t.Errorf("%d calls in %v", calls.Load(), time.Since(start))
	}
}

func TestCallerCancelIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	target, _ := fake(t, 3, time.Minute, func(_ http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		cancel()
		stall(r)
	})
	if _, err := target.Chat(ctx, providers.ChatRequest{}); !errors.Is(err, context.Canceled) || calls.Load() != 1 {
		t.Errorf("calls %d, err %v", calls.Load(), err)
	}
}

// A stream may run far longer than the timeout as long as chunks keep coming.
func TestStreamTimeoutIsBetweenChunks(t *testing.T) {
	var calls atomic.Int32
	target, _ := fake(t, 2, 150*time.Millisecond, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if calls.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		for range 6 {
			_, _ = io.WriteString(w, chunkData)
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	})
	stream, err := target.ChatStream(context.Background(), providers.ChatRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stream.Close() }()
	n := 0
	for {
		_, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		n++
		if n == 2 {
			time.Sleep(200 * time.Millisecond) // a slow client does not count
		}
	}
	if n != 6 || calls.Load() != 2 {
		t.Errorf("%d chunks, %d calls", n, calls.Load())
	}
}

func TestStalledStreamIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	target, _ := fake(t, 3, 80*time.Millisecond, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, chunkData)
		w.(http.Flusher).Flush()
		stall(r)
	})
	stream, err := target.ChatStream(context.Background(), providers.ChatRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stream.Close() }()
	if _, err := stream.Next(); err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Next(); !errors.Is(err, ErrUpstreamTimeout) || calls.Load() != 1 {
		t.Errorf("calls %d, err %v", calls.Load(), err)
	}
}

func TestSleepStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	if err := sleep(context.Background(), time.Millisecond); err != nil {
		t.Error(err)
	}
}

func TestResolve(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	var auth atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth.Store(r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()

	svc := New(Deps{DB: database, Crypto: cipher}).Service()
	file := FileCatalog{
		Providers: map[string]config.Provider{
			"a": {Kind: "openai_compatible", BaseURL: server.URL, APIKey: "sk-one", Posture: config.Posture{ZeroRetention: "enabled", TrainingUse: "no"}},
			"c": {Kind: "anthropic", APIKey: "x", Posture: config.Posture{ZeroRetention: "not_set", TrainingUse: "unknown"}},
		},
		Models: map[string]config.Model{
			"big":    {Provider: "a", Model: "vendor-big", DisplayName: "Big", MaxClass: "confidential", PriceInPerMTok: "3"},
			"small":  {Provider: "a", Model: "vendor-small", DisplayName: "Small", MaxClass: "internal"},
			"claude": {Provider: "c", Model: "x", DisplayName: "C", MaxClass: "internal"},
		},
		Routes: map[string]config.Route{
			"chat": {Primary: "big", Fallback: "small", TimeoutMS: ptr(1500), MaxRetries: ptr(4)},
		},
	}
	if err := svc.SyncFile(ctx, file); err != nil {
		t.Fatal(err)
	}

	target, err := svc.Resolve(ctx, "chat")
	if err != nil {
		t.Fatal(err)
	}
	p := target.Primary
	if target.Timeout != 1500*time.Millisecond || target.MaxRetries != 4 || p.ProviderModel != "vendor-big" ||
		p.MaxClass != "confidential" || p.ZeroRetention != "enabled" || p.PriceIn == nil || target.Fallback.Slug != "small" {
		t.Errorf("target %+v", target)
	}
	if _, err := target.Chat(ctx, providers.ChatRequest{}); err != nil || auth.Load() != "Bearer sk-one" {
		t.Errorf("auth %v, err %v", auth.Load(), err)
	}

	direct, err := svc.Resolve(ctx, "small")
	if err != nil || direct.Primary.ProviderModel != "vendor-small" || direct.Timeout != directTimeout || direct.Fallback != nil {
		t.Errorf("direct %+v, err %v", direct, err)
	}
	if claude, err := svc.Resolve(ctx, "claude"); err != nil || claude.Primary.Adapter.Kind() != providers.KindAnthropic {
		t.Errorf("anthropic: %v", err)
	}
	if _, err := svc.Resolve(ctx, "nope"); !errors.Is(err, ErrRouteNotFound) {
		t.Errorf("unknown: %v", err)
	}

	// An edited credential is used by the next request.
	changed := file.Providers["a"]
	changed.APIKey = "sk-two"
	file.Providers["a"] = changed
	delete(file.Models, "small")
	file.Routes["chat"] = config.Route{Primary: "big", TimeoutMS: ptr(1000), MaxRetries: ptr(0)}
	if err := svc.SyncFile(ctx, file); err != nil {
		t.Fatal(err)
	}
	target, err = svc.Resolve(ctx, "chat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.Chat(ctx, providers.ChatRequest{}); err != nil || auth.Load() != "Bearer sk-two" {
		t.Errorf("auth %v, err %v", auth.Load(), err)
	}
	names, err := svc.RouteNames(ctx)
	if err != nil || !slices.Equal(names, []string{"chat"}) {
		t.Errorf("names %v, err %v", names, err)
	}
	if _, err := svc.Resolve(ctx, "small"); !errors.Is(err, ErrRouteNotFound) {
		t.Errorf("disabled model: %v", err)
	}

	// Disabling the provider takes its routes with it.
	if err := svc.SyncFile(ctx, FileCatalog{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Resolve(ctx, "chat"); !errors.Is(err, ErrRouteNotFound) {
		t.Errorf("disabled route: %v", err)
	}
	if names, _ := svc.RouteNames(ctx); len(names) != 0 {
		t.Errorf("names %v", names)
	}
}
