package policy

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"slices"

	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
)

const (
	zeroRetentionEnabled = "enabled"
	// A provider is local only when its posture says so.
	zeroRetentionLocal = "local_only"

	noLocalModel = "No local model can process this data"
)

// Evaluate implements Evaluator. The policies that match decide, else the rules
// of the mode (plan 8.4). The max_class of the model holds in every case.
func (s *service) Evaluate(ctx context.Context, in Input) (Decision, error) {
	active, err := s.store.active(ctx)
	if err != nil {
		return Decision{}, err
	}
	return s.decide(ctx, active, in, &routes{catalog: s.deps.Catalog})
}

// decide judges a request by one set of compiled policies. The routes are read
// at most once, however many requests share them.
func (s *service) decide(ctx context.Context, active *compiled, in Input, routes *routes) (Decision, error) {
	// A class that does not exist is never read as harmless.
	if !slices.Contains(dataClasses, in.DataClass) {
		in.DataClass = string(privacy.ClassRestricted)
	}
	if in.CheckFailed && in.Mode != ModeMonitor && in.Mode != ModeBalanced {
		return Decision{Action: ActionBlock, Code: CodeCheckUnavailable, Message: "The privacy check is unavailable", Version: active.version}, nil
	}
	matched, err := active.matching(ctx, in)
	if err != nil {
		return Decision{}, err
	}
	out, err := s.combine(ctx, in, matched, routes)
	if err != nil {
		return Decision{}, err
	}
	if in.Direction != DirectionOutput {
		if out, err = withinMaxClass(ctx, in, out, routes); err != nil {
			return Decision{}, err
		}
	}
	out.Version = active.version
	if in.CheckFailed {
		out.Warnings = append(out.Warnings, WarningCheckFailed)
	}
	return out, nil
}

// combine joins the policies that match with the rules of the mode.
//
// A policy that lists detections and allows, masks or tokenizes is about those
// types only. The other types of the request follow the policies that are about
// the whole request, and without any, the mode. A block or a route always
// applies to the whole request, as one request cannot go two ways.
func (s *service) combine(ctx context.Context, in Input, matched []rule, routes *routes) (Decision, error) {
	if len(matched) == 0 {
		return byMode(ctx, in, routes)
	}
	var scoped, whole []rule
	for _, r := range matched {
		if len(r.When.Detection) > 0 && slices.Contains(typeActions, r.Then.Action) {
			scoped = append(scoped, r)
		} else {
			whole = append(whole, r)
		}
	}
	overrides := overridesOf(scoped, in.Detections)

	var base Decision
	switch {
	case len(whole) > 0:
		base = strongest(whole)
	case len(overrides) == 0 || hasRest(in, overrides):
		var err error
		if base, err = byMode(ctx, in, routes); err != nil {
			return Decision{}, err
		}
	default:
		// Everything that was found is covered, and nothing else is known of.
		base = Decision{Action: highest(maps.Values(overrides))}
	}
	base.MatchedRules = names(matched)
	if len(overrides) == 0 || base.Action == ActionBlock || base.Action == ActionRoute {
		return base, nil
	}
	base.Rest = base.Action
	base.Overrides = overrides
	base.Action = highest(slices.Values([]string{base.Action, highest(maps.Values(overrides))}))
	return base, nil
}

// typeActions are the actions of a policy that can be about one type.
var typeActions = []string{ActionAllow, ActionMask, ActionTokenize}

// overridesOf returns the action per type that the policies give to what was
// detected. Of two policies about one type the stronger action wins.
func overridesOf(scoped []rule, detected []string) map[string]string {
	out := map[string]string{}
	for _, r := range scoped {
		for _, kind := range r.When.Detection {
			if !slices.Contains(detected, kind) {
				continue
			}
			if old, ok := out[kind]; !ok || rank(r.Then.Action) > rank(old) {
				out[kind] = r.Then.Action
			}
		}
	}
	return out
}

// hasRest reports whether the request holds anything the overrides do not
// cover: another detected type, a class the caller declared, or a check that
// did not run. The mode decides about that.
func hasRest(in Input, overrides map[string]string) bool {
	if in.CheckFailed || (in.DeclaredClass != "" && in.DeclaredClass != string(privacy.ClassPublic)) {
		return true
	}
	for _, kind := range in.Detections {
		if _, ok := overrides[kind]; !ok {
			return true
		}
	}
	return false
}

// rank orders the actions. A logged only decision ranks below all of them.
func rank(action string) int { return slices.Index(actions, action) }

// highest returns the strongest of the actions.
func highest(list iter.Seq[string]) string {
	best := ""
	for action := range list {
		if best == "" || rank(action) > rank(best) {
			best = action
		}
	}
	return best
}

func names(matched []rule) []string {
	out := make([]string, len(matched))
	for i, r := range matched {
		out[i] = r.Name
	}
	return out
}

// strongest takes the highest action, and of equal ones the first in the file.
func strongest(matched []rule) Decision {
	best := matched[0]
	var names []string
	for _, r := range matched {
		names = append(names, r.Name)
		if slices.Index(actions, r.Then.Action) > slices.Index(actions, best.Then.Action) {
			best = r
		}
	}
	out := Decision{Action: best.Then.Action, TargetRoute: best.Then.Target, MatchedRules: names}
	if out.Action == ActionBlock {
		out.Code, out.Message = CodeBlocked, best.Then.Message
		if out.Message == "" {
			out.Message = "Request blocked by policy"
		}
	}
	return out
}

// byMode applies the table of plan 8.4.
func byMode(ctx context.Context, in Input, routes *routes) (Decision, error) {
	class := privacy.DataClass(in.DataClass)
	switch {
	case !class.Above(privacy.ClassInternal):
		return Decision{Action: ActionAllow}, nil
	case in.Mode == ModeMonitor:
		return Decision{Action: ActionLoggedOnly}, nil
	case in.Direction == DirectionOutput:
		return Decision{Action: ActionTokenize}, nil
	}
	local := in.Posture.ZeroRetention == zeroRetentionLocal
	if class == privacy.ClassConfidential {
		if in.Mode == ModeBalanced || local || in.Posture.ZeroRetention == zeroRetentionEnabled {
			return Decision{Action: ActionTokenize}, nil
		}
		return routes.local(ctx, class)
	}
	// Restricted data stays on a local model. It may be the one asked for.
	if local && !class.Above(privacy.DataClass(in.MaxClass)) {
		return Decision{Action: ActionAllow}, nil
	}
	return routes.local(ctx, class)
}

// withinMaxClass blocks a decision that would give a model more than it may
// receive. Tokenized and masked data count as internal, but only what was
// detected can be tokenized, and a declared class stays.
func withinMaxClass(ctx context.Context, in Input, d Decision, routes *routes) (Decision, error) {
	sent, limit := privacy.DataClass(in.DataClass), privacy.DataClass(in.MaxClass)
	switch d.Action {
	case ActionBlock:
		return d, nil
	case ActionTokenize, ActionMask:
		// Only when every detected value is hidden does the data count as internal.
		if len(in.Detections) > 0 && d.hidesAll(in.Detections) && sent.Above(privacy.ClassInternal) {
			sent = privacy.ClassInternal
			if declared := privacy.DataClass(in.DeclaredClass); declared.Above(sent) {
				sent = declared
			}
		}
	case ActionRoute:
		list, err := routes.list(ctx)
		if err != nil {
			return Decision{}, err
		}
		limit = "" // a route that is gone may receive nothing
		for _, r := range list {
			if r.Route == d.TargetRoute {
				limit = privacy.DataClass(r.MaxClass)
			}
		}
		if limit == "" {
			return Decision{Action: ActionBlock, Code: CodeModelNotAllowed, Message: "The target route cannot be served", MatchedRules: d.MatchedRules}, nil
		}
	}
	if sent.Above(limit) {
		return Decision{Action: ActionBlock, Code: CodeModelNotAllowed, Message: "The model is not allowed to receive this data", MatchedRules: d.MatchedRules}, nil
	}
	return d, nil
}

// routes reads the routes once per decision, and only if one is needed.
type routes struct {
	catalog catalog.Service
	read    []catalog.RouteModel
	done    bool
}

func (r *routes) list(ctx context.Context) ([]catalog.RouteModel, error) {
	if !r.done {
		read, err := r.catalog.Routes(ctx)
		if err != nil {
			return nil, fmt.Errorf("policy: list routes: %w", err)
		}
		r.read, r.done = read, true
	}
	return r.read, nil
}

// local routes to the first local route that may receive the class, else blocks.
func (r *routes) local(ctx context.Context, class privacy.DataClass) (Decision, error) {
	list, err := r.list(ctx)
	if err != nil {
		return Decision{}, err
	}
	for _, route := range list {
		if route.ZeroRetention == zeroRetentionLocal && !class.Above(privacy.DataClass(route.MaxClass)) {
			return Decision{Action: ActionRoute, TargetRoute: route.Route}, nil
		}
	}
	return Decision{Action: ActionBlock, Code: CodeBlocked, Message: noLocalModel}, nil
}
