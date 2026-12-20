package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/modules/usage"
)

type oneTarget struct {
	catalog.Service
	target catalog.Target
}

func (o oneTarget) Resolve(context.Context, string) (*catalog.Target, error) {
	target := o.target
	return &target, nil
}

func (o oneTarget) ResolveFor(ctx context.Context, name string, _ []uuid.UUID, _ *uuid.UUID) (*catalog.Target, error) {
	return o.Resolve(ctx, name)
}

type findsNothing struct{ privacy.Service }

func (findsNothing) Scan(_ context.Context, texts []string) (privacy.ScanResult, error) {
	return privacy.ScanResult{Texts: make([][]privacy.Span, len(texts)), Nested: make([][]privacy.Span, len(texts))}, nil
}

func (findsNothing) Classify(context.Context, privacy.ScanResult, privacy.DataClass) (privacy.Classification, error) {
	return privacy.Classification{}, nil
}

type allowsAll struct{}

func (allowsAll) Evaluate(context.Context, policy.Input) (policy.Decision, error) {
	return policy.Decision{Action: policy.ActionAllow}, nil
}

type records []usage.Record

func (r *records) Record(rec usage.Record) { *r = append(*r, rec) }

// Streams ask the provider for usage, and the caller only sees it when asked.
func TestStreamUsage(t *testing.T) {
	const counts = `"usage":{"prompt_tokens":5,"completion_tokens":7,"total_tokens":12}`
	var sent []string
	var refuse int // answered to a request with stream_options
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body := string(data)
		sent = append(sent, body)
		asked := strings.Contains(body, `"include_usage":true`)
		if refuse != 0 && strings.Contains(body, `"stream_options"`) {
			w.WriteHeader(refuse)
			return
		}
		_, _ = io.WriteString(w, `data: {"id":"r","object":"chat.completion.chunk","created":1,"model":"v","choices":[{"index":0,"delta":{"content":"halo dunia"},"finish_reason":"stop"}]}`+"\n\n")
		if asked {
			_, _ = io.WriteString(w, `data: {"id":"r","object":"chat.completion.chunk","created":1,"model":"v","choices":[],`+counts+"}\n\n")
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer provider.Close()
	adapter, err := providers.NewOpenAI(providers.OpenAIConfig{Kind: providers.KindOpenAICompatible, BaseURL: provider.URL})
	if err != nil {
		t.Fatal(err)
	}
	model := uuid.New()
	var got records
	g := New(Deps{
		Catalog: oneTarget{target: catalog.Target{Name: "chat", Timeout: 5 * time.Second, Primary: catalog.ModelTarget{ModelID: model, ProviderModel: "v", Adapter: adapter}}},
		Privacy: findsNothing{}, Policy: allowsAll{}, Usage: &got,
	})

	for name, tt := range map[string]struct {
		options   string
		refuse    int
		calls     int
		sees      bool // the caller gets usage
		in, out   int
		forwarded string
	}{
		"not asked":            {calls: 1, in: 5, out: 7, forwarded: `"include_usage":true`},
		"asked":                {options: `"stream_options":{"include_usage":true},`, calls: 1, sees: true, in: 5, out: 7, forwarded: `"include_usage":true`},
		"false is overruled":   {options: `"stream_options":{"include_usage":false,"x":1},`, calls: 1, in: 5, out: 7, forwarded: `"x":1`},
		"option refused, 400":  {refuse: 400, calls: 2, in: 1, out: 3},
		"option refused, 422":  {refuse: 422, calls: 2, in: 1, out: 3},
		"other errors, no try": {refuse: 401, calls: 1},
	} {
		sent, got, refuse = nil, nil, tt.refuse
		body := `{"model":"chat","stream":true,` + tt.options + `"messages":[{"role":"user","content":"halo"}]}`
		rec := httptest.NewRecorder()
		g.chat(rec, httptest.NewRequest(http.MethodPost, "/chat/completions", strings.NewReader(body)))

		out := rec.Body.String()
		if len(sent) != tt.calls || len(got) != 1 {
			t.Fatalf("%s: %d calls, %d records, %s", name, len(sent), len(got), out)
		}
		if got[0].ModelID != model || got[0].TokensIn != tt.in || got[0].TokensOut != tt.out {
			t.Errorf("%s: %+v", name, got[0])
		}
		if tt.refuse == http.StatusUnauthorized {
			continue
		}
		if !strings.Contains(out, "halo dunia") || !strings.Contains(out, "[DONE]") {
			t.Errorf("%s: %s", name, out)
		}
		if strings.Contains(out, `"usage"`) != tt.sees || strings.Contains(out, `"choices":[]`) != tt.sees {
			t.Errorf("%s: usage in the answer: %s", name, out)
		}
		last := sent[len(sent)-1]
		if tt.refuse != 0 {
			if strings.Contains(last, "stream_options") {
				t.Errorf("%s: sent again with the option: %s", name, last)
			}
		} else if !strings.Contains(last, tt.forwarded) || !strings.Contains(last, `"include_usage":true`) {
			t.Errorf("%s: sent %s", name, last)
		}
	}
}

type refusesAll struct{ usage.Limiter }

func (refusesAll) AllowRequest(context.Context, apps.Principal) usage.Verdict {
	return usage.Verdict{RetryAfter: 30 * time.Second}
}

// A request over the request limit is counted when its model can be read, and
// is answered the same either way.
func TestUsageCountsRequestLimitRefusals(t *testing.T) {
	model := uuid.New()
	catalogue := oneTarget{target: catalog.Target{Name: "chat", Primary: catalog.ModelTarget{ModelID: model}}}
	refuse := func(recorder usage.Recorder, path, body string) *httptest.ResponseRecorder {
		g := New(Deps{Catalog: catalogue, Limiter: refusesAll{}, Usage: recorder})
		rec := httptest.NewRecorder()
		handle := g.chat
		if path == "/embeddings" {
			handle = g.embeddings
		}
		handle(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
		return rec
	}
	uncounted := refuse(nil, "/chat/completions", `{"model":"chat"}`)
	padded := func(size int) string {
		body := `{"model":"chat","x":""}`
		return strings.Replace(body, `""`, `"`+strings.Repeat("a", size-len(body))+`"`, 1)
	}

	for name, tt := range map[string]struct {
		path, body string
		counted    bool
	}{
		"chat":              {"/chat/completions", `{"model":"chat","messages":[{"role":"user","content":"halo"}]}`, true},
		"embeddings":        {"/embeddings", `{"model":"chat","input":"halo"}`, true},
		"at the cap":        {"/chat/completions", padded(maxRefusedBody), true},
		"over the cap":      {"/chat/completions", padded(maxRefusedBody + 1), false},
		"not JSON":          {"/chat/completions", `{"model":"chat"`, false},
		"not an object":     {"/chat/completions", `["chat"]`, false},
		"no model":          {"/chat/completions", `{"messages":[]}`, false},
		"key of wrong case": {"/chat/completions", `{"Model":"chat"}`, false},
		"model not a name":  {"/chat/completions", `{"model":1}`, false},
	} {
		var got records
		res := refuse(&got, tt.path, tt.body)
		if res.Code != http.StatusTooManyRequests || res.Body.String() != uncounted.Body.String() ||
			res.Header().Get("Retry-After") != "30" || len(res.Header()) != len(uncounted.Header()) {
			t.Errorf("%s: %d %s %v", name, res.Code, res.Body, res.Header())
		}
		want := 0
		if tt.counted {
			want = 1
		}
		if len(got) != want || want == 1 && (got[0].ModelID != model || got[0].Decision != usage.DecisionRateLimited || got[0].TokensIn+got[0].TokensOut != 0) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// Only Balanced mode goes on without a check and alerts (plan 8.4).
func TestUsageMarksFailedChecks(t *testing.T) {
	for _, tt := range []struct {
		mode, decision string
		warning        string
		want           bool
	}{
		{policy.ModeBalanced, "allowed", policy.WarningCheckFailed, true},
		{policy.ModeBalanced, "masked", policy.WarningCheckFailed, true},
		{policy.ModeBalanced, "blocked", policy.WarningCheckFailed, false},
		{policy.ModeBalanced, "allowed", "other", false},
		{policy.ModeMonitor, "allowed", policy.WarningCheckFailed, false},
	} {
		var got records
		g := New(Deps{Usage: &got})
		ex := &exchange{principal: apps.Principal{Mode: tt.mode}, target: &catalog.Target{}}
		ex.privacy.verdict.Warnings = []string{tt.warning}
		g.count(ex, audit.Event{Decision: tt.decision})
		if len(got) != 1 || got[0].CheckFailed != tt.want || got[0].Decision != tt.decision {
			t.Errorf("%+v: %+v", tt, got)
		}
	}

	// Without a model there is nothing to count against.
	var got records
	g := New(Deps{Usage: &got})
	ex := &exchange{}
	g.count(ex, audit.Event{Decision: "error"})
	if len(got) != 0 {
		t.Errorf("%+v", got)
	}
}
