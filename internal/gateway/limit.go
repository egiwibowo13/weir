package gateway

import (
	"bytes"
	"context"
	"math"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/weirhq/weir/internal/platform/apierror"
)

// Step 2 of the pipeline (plan 8.6): rate limits. They fail open without Redis.

const (
	codeRateLimited = "rate_limited"
	typeRateLimit   = "rate_limit_error"

	warnLimitUnavailable = "ratelimit_unavailable"

	// A token is about four characters. Output tokens are not known yet.
	charsPerToken = 4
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
		g.fail(w, ex, ex.rateLimited(verdict.RetryAfter, "Request rate limit reached. Retry later"))
		return false
	}
	return true
}

// limit counts the estimated input tokens against the limit of the
// application.
func (g *Gateway) limit(ctx context.Context, ex *exchange) error {
	limit := ex.principal.AppTPMLimit
	if g.deps.Limiter == nil || limit == nil {
		return nil
	}
	verdict := g.deps.Limiter.TakeTokens(ctx, ex.principal.ApplicationID, ex.estimate(), int(*limit))
	if verdict.Unavailable {
		ex.warn(warnLimitUnavailable)
	}
	if !verdict.OK {
		return ex.rateLimited(verdict.RetryAfter, "Token rate limit reached. Retry later")
	}
	ex.estimated, ex.settle = ex.estimate(), verdict.Settle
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

// settleTokens replaces the estimate once the request is over: with what the
// provider counted, or with nothing when it gave no answer.
func (ex *exchange) settleTokens() {
	if ex.settle == nil {
		return
	}
	switch {
	case ex.usage != nil:
		ex.settle(ex.req.Context(), ex.usage.PromptTokens+ex.usage.CompletionTokens)
	case ex.status != http.StatusOK:
		ex.settle(ex.req.Context(), 0)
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
		for _, tool := range chat.Tools {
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
