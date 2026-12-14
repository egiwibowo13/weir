package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/weirhq/weir/internal/modules/audit"
	"github.com/weirhq/weir/internal/modules/catalog/providers"
	"github.com/weirhq/weir/internal/modules/policy"
	"github.com/weirhq/weir/internal/modules/privacy"
	"github.com/weirhq/weir/internal/platform/apierror"
)

// Step 9 of the pipeline (plan 8.6). The event holds identifiers, types and
// counts, never content or values.

const (
	endUserHeader = "X-End-User"

	codeAuditUnavailable = "audit_unavailable"
	codeClientClosed     = "client_closed"
	// statusClientClosed records a caller that left before the answer.
	statusClientClosed = 499
)

// begin takes a place in the audit trail before anything is done for a request.
// Strict mode refuses the request when there is none. done must be called once
// the request is over.
func (g *Gateway) begin(w http.ResponseWriter, ex *exchange) (done func(), ok bool) {
	if g.deps.Audit == nil {
		return func() {}, true
	}
	strict := ex.principal.Mode != policy.ModeMonitor && ex.principal.Mode != policy.ModeBalanced
	slot, err := g.deps.Audit.Reserve(ex.req.Context(), strict)
	if err != nil {
		g.fail(w, ex, &apierror.Error{
			Status: http.StatusServiceUnavailable, Code: codeAuditUnavailable, Type: typeInternal,
			Message: "The request cannot be recorded and is refused in strict mode",
		})
		return nil, false
	}
	started := time.Now()
	return func() {
		// A panic may come after the status was set, as in a stream.
		p := recover()
		if p != nil {
			ex.errorCode = "internal_error"
		}
		slot.Write(ex.event(time.Since(started)))
		if p != nil {
			panic(p)
		}
	}, true
}

// event describes the request after it was answered.
func (ex *exchange) event(total time.Duration) audit.Event {
	principal := ex.principal
	weir := max(total-ex.modelTime, 0)
	ev := audit.Event{
		Kind: audit.KindRequest, ApplicationID: &principal.ApplicationID, APIKeyID: &principal.APIKeyID,
		Mode: principal.Mode, EndUserHash: endUserHash(principal.TokenSecret, ex.req.Header.Get(endUserHeader)),
		DataClass: string(ex.privacy.class), Detections: counts(ex.privacy),
		MatchedRules: ex.privacy.verdict.MatchedRules, PolicyVersion: ex.privacy.verdict.Version,
		LatencyWeir: &weir, StatusCode: ex.status, ErrorCode: ex.errorCode, Warnings: slices.Concat(ex.warnings, ex.privacy.warnings),
	}
	if ex.status == 0 {
		// Nothing was answered, as after a panic.
		ev.StatusCode, ev.ErrorCode = http.StatusInternalServerError, "internal_error"
	}
	if ex.modelTime > 0 {
		ev.LatencyModel = &ex.modelTime
	}
	if ex.target != nil {
		model := ex.target.Primary
		ev.RouteName, ev.ModelID, ev.ProviderID = ex.target.Name, &model.ModelID, &model.ProviderID
	}
	if ex.usage != nil {
		ev.TokensIn, ev.TokensOut = &ex.usage.PromptTokens, &ex.usage.CompletionTokens
	}
	if ex.retryAfter > 0 { // over a limit of Weir, not of the provider
		ev.Decision = "rate_limited"
		return ev
	}
	switch ev.ErrorCode {
	case "":
		ev.Decision = ex.decision
	case policy.CodeBlocked, policy.CodeModelNotAllowed, policy.CodeCheckUnavailable:
		ev.Decision = "blocked"
	default:
		ev.Decision = "error"
		// Hidden or moved data has reached a provider, whatever came of it.
		if ex.decision == decisionMasked || ex.decision == decisionKeptLocal {
			ev.Decision = ex.decision
		}
	}
	return ev
}

// timed adds the time a call to the provider took.
func (ex *exchange) timed(start time.Time) {
	ex.modelTime += time.Since(start)
}

// abandoned records that the caller left.
func (ex *exchange) abandoned(ctx context.Context, err error) bool {
	if ctx.Err() == nil || !errors.Is(err, context.Canceled) {
		return false
	}
	ex.status, ex.errorCode = statusClientClosed, codeClientClosed
	return true
}

// endUserHash keys the end user with the secret of the application, so that the
// same person cannot be followed across applications.
func endUserHash(secret []byte, user string) string {
	if user == "" || len(secret) == 0 {
		return ""
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("end_user\x00" + user))
	return hex.EncodeToString(mac.Sum(nil))
}

// counts is how many values of each type were found.
func counts(state privacyState) []audit.Detection {
	byType := map[string]int{}
	for i, texts := range state.found.Texts {
		// A value can be in both lists, and is counted once.
		seen := map[privacy.Span]bool{}
		for _, s := range slices.Concat(texts, state.found.Nested[i]) {
			key := privacy.Span{Type: s.Type, Start: s.Start, End: s.End}
			if !seen[key] {
				seen[key] = true
				byType[s.Type]++
			}
		}
	}
	out := make([]audit.Detection, 0, len(byType))
	for _, name := range slices.Sorted(maps.Keys(byType)) {
		out = append(out, audit.Detection{Type: name, Count: byType[name]})
	}
	return out
}

// used keeps the token counts a provider reports.
func (ex *exchange) used(usage *providers.Usage) {
	if usage != nil {
		ex.usage = usage
	}
}
