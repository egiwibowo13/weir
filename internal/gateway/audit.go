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

	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/telemetry"
)

// Step 9 of the pipeline (plan 8.6). Events and usage hold identifiers, types and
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
// the request is over: it writes the audit event and counts the usage.
func (g *Gateway) begin(w http.ResponseWriter, ex *exchange) (done func(), ok bool) {
	var slot audit.Slot
	if g.deps.Audit != nil {
		strict := ex.principal.Mode != policy.ModeMonitor && ex.principal.Mode != policy.ModeBalanced
		var err error
		if slot, err = g.deps.Audit.Reserve(ex.req.Context(), strict); err != nil {
			g.fail(w, ex, &apierror.Error{
				Status: http.StatusServiceUnavailable, Code: codeAuditUnavailable, Type: typeInternal,
				Message: "The request cannot be recorded and is refused in strict mode",
			})
			return nil, false
		}
	}
	started := time.Now()
	return func() {
		// A panic may come after the status was set, as in a stream.
		p := recover()
		if p != nil {
			ex.errorCode = "internal_error"
		}
		total := time.Since(started)
		ev := ex.event(total)
		g.trace(ex, ev, total)
		// Usage comes first: at shutdown it is written once the audit trail has
		// every event, which then means every request is counted.
		g.count(ex, ev)
		if slot != nil {
			slot.Write(ev)
		}
		if p != nil {
			panic(p)
		}
	}, true
}

// trace emits one span per finished request. It carries names only: the route,
// the provider slug, the decision and the duration.
func (g *Gateway) trace(ex *exchange, ev audit.Event, total time.Duration) {
	if g.deps.Tracer == nil {
		return
	}
	span := telemetry.RequestSpan{Route: ev.RouteName, Decision: ev.Decision, Duration: total}
	if ex.target != nil {
		span.Provider = ex.target.Used().ProviderSlug
	}
	g.deps.Tracer.RecordRequest(ex.req.Context(), span)
}

// event describes the request after it was answered.
func (ex *exchange) event(total time.Duration) audit.Event {
	principal := ex.principal
	weir := max(total-ex.modelTime, 0)
	ev := audit.Event{
		Kind: audit.KindRequest, ApplicationID: &principal.ApplicationID, APIKeyID: &principal.APIKeyID,
		Mode: principal.Mode, EndUserHash: endUserHash(principal.TokenSecret, ex.req.Header.Get(endUserHeader)),
		DataClass: string(ex.privacy.class), Detections: counts(ex.privacy),
		OutputDetections: ex.outputDetections(),
		MatchedRules:     ex.privacy.verdict.MatchedRules, PolicyVersion: ex.privacy.verdict.Version,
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
		model := ex.target.Used()
		ev.RouteName, ev.ModelID, ev.ProviderID = ex.target.Name, &model.ModelID, &model.ProviderID
		ev.CostUSD = ex.cost()
	}
	if ex.usage != nil {
		ev.TokensIn, ev.TokensOut = &ex.usage.PromptTokens, &ex.usage.CompletionTokens
	}
	if ex.retryAfter > 0 { // over a limit of Weir, not of the provider
		ev.Decision = usage.DecisionRateLimited
		return ev
	}
	switch ev.ErrorCode {
	case "":
		ev.Decision = ex.decision
	case policy.CodeBlocked, policy.CodeModelNotAllowed, policy.CodeCheckUnavailable:
		ev.Decision = usage.DecisionBlocked
	case codeBudgetExceeded:
		ev.Decision = decisionBudgetBlocked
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

// count adds the request to the usage of its key and model. A request that was
// refused before its model was known has none to count it against.
func (g *Gateway) count(ex *exchange, ev audit.Event) {
	if g.deps.Usage == nil || ex.target == nil {
		return
	}
	in, out := ex.tokens()
	var cost decimal.Decimal
	if ev.CostUSD != nil {
		cost = *ev.CostUSD
	}
	g.deps.Usage.Record(usage.Record{
		APIKeyID: ex.principal.APIKeyID, ApplicationID: ex.principal.ApplicationID,
		ModelID: ex.target.Used().ModelID, TokensIn: in, TokensOut: out, CostUSD: cost, Decision: ev.Decision,
		// Monitor mode only warns, and Strict mode refuses (plan 8.4).
		CheckFailed: ex.principal.Mode == policy.ModeBalanced && ev.Decision != usage.DecisionBlocked &&
			slices.Contains(ex.privacy.verdict.Warnings, policy.WarningCheckFailed),
	})
}

// cost is what the tokens cost at the prices of the model that answered. It is
// nil when the model has no price, so that the cost shows as unknown, not zero.
func (ex *exchange) cost() *decimal.Decimal {
	if ex.target == nil {
		return nil
	}
	model := ex.target.Used()
	in, out := ex.tokens()
	return usage.Cost(in, out, model.PriceIn, model.PriceOut)
}

// used keeps the token counts a provider reports.
func (ex *exchange) used(usage *providers.Usage) {
	if usage != nil {
		ex.usage = usage
	}
}
