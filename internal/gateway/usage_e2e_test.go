package gateway

import (
	"context"
	"strings"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
)

const mockUsage = `,"usage":{"prompt_tokens":5,"completion_tokens":7,"total_tokens":12}`

type counted struct {
	requests, tokensIn, tokensOut, masked, keptLocal, blocked int
}

// recording starts an instance that counts usage, and returns a function that
// writes what it counted and reads it for one application.
func recording(t *testing.T, e *privacyEnv) func(mode string) counted {
	t.Helper()
	module := usage.New(usage.Deps{DB: e.database, Clock: clock.System{}})
	e.recorder = module.Recorder()
	e.url = e.serve(nil)
	return func(mode string) counted {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		module.Run(ctx)
		var got counted
		err := e.database.Pool.QueryRow(context.Background(), `
			select coalesce(sum(u.requests), 0), coalesce(sum(u.tokens_in), 0), coalesce(sum(u.tokens_out), 0),
				coalesce(sum(u.masked), 0), coalesce(sum(u.kept_local), 0), coalesce(sum(u.blocked), 0)
			from usage_daily u join applications a on a.id = u.application_id where a.name = $1`, mode).
			Scan(&got.requests, &got.tokensIn, &got.tokensOut, &got.masked, &got.keptLocal, &got.blocked)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
}

func streamed(body, options string) string {
	return strings.Replace(body, `{`, `{"stream":true,`+options, 1)
}

// The usage matches the requests that the mock providers served.
func TestUsageIsCounted(t *testing.T) {
	e := privacySetup(t, config.NER{})
	e.cloud.usage, e.local.usage = mockUsage, mockUsage
	stored := recording(t, e)
	const email = "rina@contoh.co.id"
	send := func(mode, body string, status int) reply {
		t.Helper()
		r := e.post(t, mode, "/chat/completions", body, "")
		if r.status != status {
			t.Fatalf("%d %s", r.status, r.body)
		}
		return r
	}

	for range 3 {
		send("balanced", chat("chat", "halo"), 200)
	}
	send("balanced", chat("chat", "mail "+email), 200)
	send("balanced", chat("chat", "card 5500005555555559"), 200)
	send("balanced", chat("chat", "kunci AKIAABCDEFGHIJKLMNOP"), 403)
	send("balanced", chat("nope", "halo"), 404) // no model to count it against

	// A stream is counted by the provider although the caller did not ask.
	r := send("balanced", streamed(chat("chat", "halo"), ""), 200)
	if sent := e.cloud.received(); !strings.Contains(sent, `"include_usage":true`) {
		t.Errorf("usage was not asked for: %s", sent)
	}
	if strings.Contains(r.body, `"usage"`) || strings.Contains(r.body, `"choices":[]`) || !strings.Contains(r.body, "[DONE]") {
		t.Errorf("the caller got usage it did not ask for: %s", r.body)
	}
	// Other stream options are kept, and a false one is overruled.
	r = send("balanced", streamed(chat("chat", "halo"), `"stream_options":{"include_usage":false,"x":1},`), 200)
	if sent := e.cloud.received(); !strings.Contains(sent, `"include_usage":true`) || !strings.Contains(sent, `"x":1`) || strings.Contains(r.body, `"usage"`) {
		t.Errorf("sent %s, got %s", sent, r.body)
	}
	// A caller that asks gets the counts.
	r = send("balanced", streamed(chat("chat", "halo"), `"stream_options":{"include_usage":true},`), 200)
	if !strings.Contains(r.body, `"prompt_tokens":5`) {
		t.Errorf("no usage in %s", r.body)
	}
	if got := e.post(t, "balanced", "/embeddings", `{"model":"chat","input":"halo"}`, ""); got.status != 200 {
		t.Fatalf("%d %s", got.status, got.body)
	}

	// 3 allowed, 1 masked, 1 kept local, 1 blocked, 3 streams and embeddings.
	// The mock counts 5 and 7 tokens, except for the blocked request, which
	// reached no model, and embeddings, where it reports none: 4 characters are
	// estimated as 1 token.
	want := counted{requests: 10, tokensIn: 8*5 + 1, tokensOut: 8 * 7, masked: 1, keptLocal: 1, blocked: 1}
	if got := stored("balanced"); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}

	// A provider that fails used no tokens, but the request was made.
	e.cloud.failWith(500)
	send("monitor", chat("chat", "halo"), 502)
	e.cloud.failWith(0)
	if got := stored("monitor"); got != (counted{requests: 1}) {
		t.Errorf("failed request: %+v", got)
	}

	// A server that refuses stream_options still streams, and the tokens are
	// estimated.
	e.cloud.refuseStreamOptions()
	e.cloud.received()
	r = send("strict", streamed(chat("chat", "halo"), ""), 200)
	if sent := e.cloud.received(); strings.Contains(sent, "stream_options") || !strings.Contains(r.body, "[DONE]") {
		t.Errorf("sent %s, got %s", sent, r.body)
	}
	if got := stored("strict"); got.requests != 1 || got.tokensIn != 1 || got.tokensOut == 0 {
		t.Errorf("estimated: %+v", got)
	}
}

// Refusals by the rate limits are counted against the model asked for.
func TestUsageCountsRateLimitRefusals(t *testing.T) {
	ctx := context.Background()
	e := privacySetup(t, config.NER{})
	limited(t, e, "tpm_limit", "balanced", 1)
	limited(t, e, "rpm_limit", "monitor", 1)
	module := usage.New(usage.Deps{DB: e.database, Clock: clock.System{}})
	e.recorder = module.Recorder()
	// Limits fail open without Redis, so this needs a real one.
	container, err := redis.Run(ctx, "redis:7-alpine")
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	url, err := container.ConnectionString(ctx)
	if err != nil {
		t.Fatal(err)
	}
	e.url = e.serve(limiterFor(t, url, e))
	got := e.post(t, "balanced", "/chat/completions", chat("chat", strings.Repeat("kata ", 20)), "")
	if got.status != 429 {
		t.Fatalf("%d %s", got.status, got.body)
	}
	for _, status := range []int{200, 429} { // one request per minute
		if got := e.post(t, "monitor", "/chat/completions", chat("chat", "halo"), ""); got.status != status {
			t.Fatalf("%d %s, want %d", got.status, got.body, status)
		}
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	module.Run(stopped)
	var requests, rejected, tokens int
	err = e.database.Pool.QueryRow(ctx, `select coalesce(sum(requests), 0), coalesce(sum(rate_limited), 0), coalesce(sum(tokens_in + tokens_out), 0) from usage_daily`).
		Scan(&requests, &rejected, &tokens)
	// Only the request that was served used tokens, estimated at 1 for "halo"
	// and more for the answer.
	if err != nil || requests != 3 || rejected != 2 || tokens == 0 {
		t.Errorf("%d requests, %d rate limited, %d tokens, %v", requests, rejected, tokens, err)
	}
}
