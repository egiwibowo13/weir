package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"

	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// Steps 4 to 6 of the pipeline (plan 8.6). Nothing here may log content.

const (
	classHeader = "X-Weir-Data-Class"

	decisionMasked    = "masked"
	decisionKeptLocal = "kept_local"
	decisionLogged    = "logged_only"

	typePolicy = "weir_policy"

	// Warnings of a request that went on with something unchecked.
	warnAttachment = "attachment_not_checked"
	warnTokenInput = "token_input_not_checked"

	zeroRetentionLocal = "local_only"
)

// privacyState is what the privacy steps know about a request.
type privacyState struct {
	tree      map[string]any // the request
	collector collector
	found     privacy.ScanResult // per leaf, offsets within its value
	verdict   policy.Decision
	class     privacy.DataClass
	declared  privacy.DataClass
	types     []string        // detected types of the classification
	mapping   privacy.Mapping // tokens of this request
	warnings  []string
	// known holds the normalized values found in the request. It stays in
	// memory, and tells the output scan what is not new.
	known map[string]bool
}

func (ex *exchange) request() any {
	if ex.chat != nil {
		return ex.chat
	}
	return ex.embeddings
}

// scan reads every text of the request and runs the detectors on it.
func (g *Gateway) scan(ctx context.Context, ex *exchange) error {
	data, err := json.Marshal(ex.request())
	if err != nil {
		return fmt.Errorf("gateway: encode request: %w", err)
	}
	decoded, err := decodeTree(data)
	if err != nil {
		return err
	}
	tree, ok := decoded.(map[string]any)
	if !ok {
		return invalidRequest("Request body is not a JSON object")
	}
	// The end user of the application is never passed on.
	delete(tree, "user")
	ex.privacy.tree = tree

	strict := ex.principal.Mode != policy.ModeMonitor && ex.principal.Mode != policy.ModeBalanced
	if attachments(tree) {
		if strict {
			return invalidRequest("Images, audio and files cannot be checked and are not allowed in strict mode")
		}
		ex.privacy.warnings = append(ex.privacy.warnings, warnAttachment)
	}
	if ex.embeddings != nil && ex.embeddings.Input.Tokens != nil {
		if ex.principal.Mode != policy.ModeMonitor {
			return invalidRequest("Token IDs cannot be checked. Send the input as text")
		}
		ex.privacy.warnings = append(ex.privacy.warnings, warnTokenInput)
	}

	// Token IDs hold no text, and only get this far in monitor mode.
	if ex.embeddings != nil && ex.embeddings.Input.Tokens != nil {
		defer func(input any) { tree["input"] = input }(tree["input"])
		delete(tree, "input")
	}
	ex.privacy.collector.walk(tree, "", func(any) {}, nil)
	found, err := g.deps.Privacy.Scan(ctx, ex.privacy.collector.texts())
	if err != nil {
		return fmt.Errorf("gateway: scan: %w", err)
	}
	for i, l := range ex.privacy.collector.leaves {
		texts, nested := found.Texts[i], found.Nested[i]
		// Dropping a name found by the NER service must not drop what it
		// covered.
		if l.identifier {
			texts = slices.Concat(texts, nested)
		}
		found.Texts[i], found.Nested[i] = l.detections(texts), l.detections(nested)
	}
	ex.privacy.found = found
	ex.privacy.known = map[string]bool{}
	for i, l := range ex.privacy.collector.leaves {
		value := l.value()
		for _, s := range slices.Concat(found.Texts[i], found.Nested[i]) {
			if s.Start >= 0 && s.End <= len(value) && s.Start < s.End {
				ex.privacy.known[normalizeValue(value[s.Start:s.End])] = true
			}
		}
	}
	return nil
}

// decide classifies the request and asks the policies what to do with it.
func (g *Gateway) decide(ctx context.Context, ex *exchange) error {
	var declared privacy.DataClass
	if ex.declared != "" {
		class, err := privacy.ParseDataClass(ex.declared)
		if err != nil {
			return invalidRequest(classHeader + " is not a data class")
		}
		declared = class
	}
	failed := len(ex.privacy.found.Failed) > 0
	classified, err := g.deps.Privacy.Classify(ctx, ex.privacy.found, declared)
	if err != nil {
		// The classes set by an admin were never read. What was found still
		// counts as confidential, so that it is protected.
		g.logFailure(ex.req, err)
		failed = true
		classified = fallbackClass(ex.privacy.found, declared)
	}
	if classified.Class == "" {
		classified.Class = privacy.ClassPublic
	}
	ex.privacy.class, ex.privacy.declared, ex.privacy.types = classified.Class, declared, classified.Types

	model := ex.target.Primary
	verdict, err := g.deps.Policy.Evaluate(ctx, policy.Input{
		Direction: policy.DirectionInput, DataClass: string(classified.Class), DeclaredClass: string(declared),
		ProviderKind: model.ProviderKind, Provider: model.ProviderSlug, MaxClass: model.MaxClass,
		Application: ex.principal.Application, Mode: ex.principal.Mode, Detections: classified.Types,
		Posture:     policy.Posture{ZeroRetention: model.ZeroRetention, TrainingUse: model.TrainingUse},
		CheckFailed: failed,
	})
	if err != nil {
		return fmt.Errorf("gateway: policy: %w", err)
	}
	ex.privacy.verdict = verdict
	ex.privacy.warnings = append(ex.privacy.warnings, verdict.Warnings...)
	if len(ex.privacy.warnings) > 0 {
		g.deps.Logger.WarnContext(ctx, "request went on with parts unchecked",
			slog.String("request_id", httpx.RequestIDFrom(ctx)), slog.Any("warnings", ex.privacy.warnings),
			slog.Any("failed_detectors", ex.privacy.found.Failed))
	}
	return nil
}

// fallbackClass classifies with the defaults that matter most, so that
// policies still see the types and a card or health term stays restricted.
func fallbackClass(found privacy.ScanResult, floor privacy.DataClass) privacy.Classification {
	types := map[string]bool{}
	for _, spans := range slices.Concat(found.Texts, found.Nested) {
		for _, s := range spans {
			types[s.Type] = true
		}
	}
	out := privacy.Classification{Class: floor, Types: slices.Sorted(maps.Keys(types))}
	least := privacy.ClassPublic
	switch {
	case types["CREDIT_CARD"] || types["HEALTH_TERMS"]:
		least = privacy.ClassRestricted
	case len(types) > 0:
		least = privacy.ClassConfidential
	}
	if least.Above(out.Class) {
		out.Class = least
	}
	return out
}

// transform blocks the request, moves it to another route or hides its data,
// and builds what is sent.
func (g *Gateway) transform(ctx context.Context, ex *exchange) error {
	verdict := ex.privacy.verdict
	ex.decision = decisionAllowed
	switch verdict.Action {
	case policy.ActionAllow:
		if ex.target.Primary.ZeroRetention == zeroRetentionLocal && ex.privacy.class == privacy.ClassRestricted {
			ex.decision = decisionKeptLocal
		}
	case policy.ActionLoggedOnly:
		ex.decision = decisionLogged
	case policy.ActionTokenize, policy.ActionMask:
		changed, err := g.hide(ex)
		if err != nil {
			return err
		}
		if changed {
			ex.decision = decisionMasked
		}
	case policy.ActionRoute:
		// Vectors of another model cannot be mixed with the ones asked for.
		if ex.embeddings != nil {
			return blocked(policy.CodeModelNotAllowed, "The model is not allowed to receive this data")
		}
		target, err := g.deps.Catalog.Resolve(ctx, verdict.TargetRoute)
		if err != nil {
			return fmt.Errorf("gateway: resolve target route: %w", err)
		}
		ex.target = target
		if target.Primary.ZeroRetention == zeroRetentionLocal {
			ex.decision = decisionKeptLocal
		}
	case policy.ActionBlock:
		return blocked(verdict.Code, verdict.Message)
	default:
		return fmt.Errorf("gateway: unknown action")
	}
	g.allowFallback(ctx, ex)
	return ex.rebuild()
}

// sentClass is the class of what the provider receives. Tokenized and masked
// data count as internal, and a declared class stays (as in the policy module).
func (ex *exchange) sentClass() privacy.DataClass {
	sent := ex.privacy.class
	if ex.decision == decisionMasked && sent.Above(privacy.ClassInternal) {
		sent = privacy.ClassInternal
		if ex.privacy.declared.Above(sent) {
			sent = ex.privacy.declared
		}
	}
	return sent
}

// allowFallback lets the route fall back to its second model only when that
// model may see the data as it is sent. Data that is kept local or restricted
// never goes to a model that is not local, and the policies must treat the
// fallback no stricter than the model that was chosen.
func (g *Gateway) allowFallback(ctx context.Context, ex *exchange) {
	fallback := ex.target.Fallback
	if fallback == nil || ex.embeddings != nil || ex.privacy.verdict.Action == policy.ActionBlock {
		return
	}
	sent := ex.sentClass()
	cloud := fallback.ZeroRetention != zeroRetentionLocal
	if sent.Above(privacy.DataClass(fallback.MaxClass)) ||
		(cloud && (sent == privacy.ClassRestricted || ex.decision == decisionKeptLocal)) {
		return
	}
	// A move to a local route is done, and what it sends is not hidden.
	action := ex.privacy.verdict.Action
	if action == policy.ActionRoute {
		action = policy.ActionAllow
	}
	verdict, err := g.deps.Policy.Evaluate(ctx, policy.Input{
		Direction: policy.DirectionInput, DataClass: string(sent), DeclaredClass: string(ex.privacy.declared),
		ProviderKind: fallback.ProviderKind, Provider: fallback.ProviderSlug, MaxClass: fallback.MaxClass,
		Application: ex.principal.Application, Mode: ex.principal.Mode, Detections: ex.privacy.types,
		Posture: policy.Posture{ZeroRetention: fallback.ZeroRetention, TrainingUse: fallback.TrainingUse},
	})
	if err != nil {
		g.logFailure(ex.req, err)
		return
	}
	if verdict.Action != policy.ActionAllow && verdict.Action != policy.ActionLoggedOnly && verdict.Action != action {
		return
	}
	ex.target.FallbackAllowed = func(m catalog.ModelTarget) bool { return m.ModelID == fallback.ModelID }
}

// hide swaps the detected values for tokens or their type, as the verdict says
// for each type. Values of a type that the verdict leaves alone stay as they are.
func (g *Gateway) hide(ex *exchange) (changed bool, err error) {
	verdict := ex.privacy.verdict
	if verdict.Action == policy.ActionTokenize {
		if len(ex.principal.TokenSecret) == 0 {
			return false, fmt.Errorf("gateway: application has no token secret")
		}
		ex.privacy.mapping = privacy.Mapping{}
	}
	how := func(kind string) string {
		switch verdict.For(kind) {
		case policy.ActionTokenize:
			return privacy.HideTokenize
		case policy.ActionMask:
			return privacy.HideMask
		}
		return ""
	}
	for i, l := range ex.privacy.collector.leaves {
		spans := ex.privacy.found.Texts[i]
		hidden := slices.ContainsFunc(spans, func(s privacy.Span) bool { return how(s.Type) != "" })
		if !hidden {
			continue
		}
		changed = true
		if l.remove != nil {
			l.remove()
			continue
		}
		l.set(privacy.Hide(l.value(), spans, how, ex.principal.TokenSecret, ex.privacy.mapping))
	}
	return changed, nil
}

// rebuild replaces the request with what is in the tree.
func (ex *exchange) rebuild() error {
	for _, finish := range ex.privacy.collector.finish {
		finish()
	}
	data, err := json.Marshal(ex.privacy.tree)
	if err != nil {
		return fmt.Errorf("gateway: encode request: %w", err)
	}
	// Unmarshal keeps fields that are absent, so the request starts empty.
	if ex.chat != nil {
		*ex.chat = emptyChat
		err = json.Unmarshal(data, ex.chat)
	} else {
		*ex.embeddings = emptyEmbeddings
		err = json.Unmarshal(data, ex.embeddings)
	}
	if err != nil {
		return fmt.Errorf("gateway: rebuild request: %w", err)
	}
	return nil
}

func blocked(code, message string) *apierror.Error {
	out := &apierror.Error{Status: http.StatusForbidden, Code: code, Type: typePolicy, Message: message}
	if code == policy.CodeCheckUnavailable {
		out.Status, out.Type = http.StatusServiceUnavailable, typeInternal
	}
	return out
}
