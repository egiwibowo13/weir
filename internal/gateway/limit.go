package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
)

// Step 2 of the pipeline (plan 8.6): rate limits. They fail open without Redis.

const (
	codeRateLimited = "rate_limited"
	typeRateLimit   = "rate_limit_error"

	warnLimitUnavailable = "ratelimit_unavailable"

	// A token is about four characters. Output tokens are not known yet.
	charsPerToken = 4

	// maxRefusedBody is how much of a request over its limit is read to count
	// it. Such requests must stay cheap.
	maxRefusedBody = 64 << 10
)

// allowRequest applies the request limits of the key and the application,
// before the body is read.
func (g *Gateway) allowRequest(w http.ResponseWriter, ex *exchange) bool {
	if g.deps.Limiter == nil {
		return true
	}
	verdict := g.deps.Limiter.AllowRequest(ex.req.Context(), ex.principal)
	if verdict.Unavailable {
		ex.warn(warnLimitUnavailable)
	}
	if !verdict.OK {
		// The body is not read yet, and usage needs to know the model.
		if g.deps.Usage != nil {
			g.countAgainst(ex, modelOf(ex.req.Body))
		}
		g.fail(w, ex, ex.rateLimited(verdict.RetryAfter, "Request rate limit reached. Retry later"))
		return false
	}
	return true
}

// modelOf reads the model that a refused request asked for, and nothing else.
// It is empty when the body is larger than maxRefusedBody or cannot be read.
func modelOf(body io.Reader) string {
	// Not http.MaxBytesReader, which would change how the refusal is answered.
	data, err := io.ReadAll(io.LimitReader(body, maxRefusedBody+1))
	if err != nil || len(data) > maxRefusedBody {
		return ""
	}
	// A map matches the exact key only, as the request types do.
	var fields map[string]json.RawMessage
	var model string
	if json.Unmarshal(data, &fields) != nil || json.Unmarshal(fields["model"], &model) != nil {
		return ""
	}
	return model
}

// countAgainst notes the model of a refused request, so that usage counts the
// refusal. A name that does not resolve leaves it uncounted.
func (g *Gateway) countAgainst(ex *exchange, model string) {
	if g.deps.Usage == nil || model == "" {
		return
	}
	if target, err := g.deps.Catalog.Resolve(ex.req.Context(), model); err == nil {
		ex.target = target
	}
}

// limit counts the estimated input tokens against the limit of the
// application.
func (g *Gateway) limit(ctx context.Context, ex *exchange) error {
	limit := ex.principal.AppTPMLimit
	if g.deps.Limiter == nil || limit == nil {
		return nil
	}
	estimate := ex.estimate()
	verdict := g.deps.Limiter.TakeTokens(ctx, ex.principal.ApplicationID, estimate, int(*limit))
	if verdict.Unavailable {
		ex.warn(warnLimitUnavailable)
	}
	if !verdict.OK {
		message := "Token rate limit reached. Retry later"
		if estimate > int(*limit) {
			message = "The request is larger than the token limit per minute"
		}
		g.countAgainst(ex, ex.model)
		return ex.rateLimited(verdict.RetryAfter, message)
	}
	ex.estimated, ex.settle = estimate, verdict.Settle
	return nil
}

func (ex *exchange) warn(warning string) {
	for _, have := range ex.warnings {
		if have == warning {
			return
		}
	}
	ex.warnings = append(ex.warnings, warning)
}

func (ex *exchange) rateLimited(retryAfter time.Duration, message string) error {
	ex.retryAfter = max(int(math.Ceil(retryAfter.Seconds())), 1)
	return &apierror.Error{Status: http.StatusTooManyRequests, Code: codeRateLimited, Type: typeRateLimit, Message: message}
}

func setRetryAfter(w http.ResponseWriter, ex *exchange) {
	if ex.retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(ex.retryAfter))
	}
}

// settleTokens replaces the estimate once the request is over.
func (ex *exchange) settleTokens() {
	if ex.settle == nil {
		return
	}
	in, out := ex.tokens()
	ex.settle(ex.req.Context(), in+out)
}

// tokens is what the request used of the model: the count of the provider, or
// without one the estimate and the output seen. Only a request that never
// reached a provider, or that it answered with an error, used none: a caller
// that leaves, or a provider that times out, has still used the model.
func (ex *exchange) tokens() (in, out int) {
	switch {
	case ex.usage != nil:
		return ex.usage.PromptTokens, ex.usage.CompletionTokens
	case !ex.sent || ex.refused:
		return 0, 0
	}
	if in = ex.estimated; in == 0 { // there is no token limit
		in = ex.estimate()
	}
	return in, tokensOf(ex.output)
}

func tokensOf(chars int) int { return (chars + charsPerToken - 1) / charsPerToken }

// sawOutput counts the text a model wrote, for providers that report no usage.
func (ex *exchange) sawOutput(m providers.Message) {
	ex.sawText(m.Content.Text)
	for _, part := range m.Content.Parts {
		ex.sawText(part.Text)
	}
	ex.sawText(m.Refusal)
	ex.sawCalls(m.ToolCalls)
}

// sawDelta does the same for a piece of a stream.
func (ex *exchange) sawDelta(d providers.Delta) {
	ex.sawText(d.Content)
	ex.sawText(d.Refusal)
	ex.sawCalls(d.ToolCalls)
}

func (ex *exchange) sawText(s *string) {
	if s != nil {
		ex.output += utf8.RuneCountInString(*s)
	}
}

func (ex *exchange) sawCalls(calls []providers.ToolCall) {
	for _, call := range calls {
		ex.output += utf8.RuneCountInString(call.Function.Arguments)
	}
}

// estimate counts the input tokens from the length of the text. Images and
// audio are not counted.
func (ex *exchange) estimate() int {
	chars := 0
	count := func(s string) { chars += utf8.RuneCountInString(s) }
	if chat := ex.chat; chat != nil {
		for _, m := range chat.Messages {
			if m.Content.Text != nil {
				count(*m.Content.Text)
			}
			for _, part := range m.Content.Parts {
				if part.Text != nil {
					count(*part.Text)
				}
			}
			for _, call := range m.ToolCalls {
				count(call.Function.Arguments)
			}
		}
		chars += len(chat.ResponseFormat) + len(chat.ToolChoice)
		for _, tool := range chat.Tools {
			count(tool.Function.Name)
			count(tool.Function.Description)
			chars += len(tool.Function.Parameters)
		}
	}
	tokens := 0
	if e := ex.embeddings; e != nil {
		if e.Input.Text != nil {
			count(*e.Input.Text)
		}
		for _, s := range e.Input.Texts {
			count(s)
		}
		// Token IDs are one number each, in a list or a list of lists.
		if len(e.Input.Tokens) > 0 {
			tokens = bytes.Count(e.Input.Tokens, []byte(",")) + 1
		}
	}
	return max(tokens+(chars+charsPerToken-1)/charsPerToken, 1)
}
