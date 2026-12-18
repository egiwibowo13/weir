package policy

import (
	"context"
	"fmt"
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

	var out Decision
	if len(matched) > 0 {
		out = strongest(matched)
	} else if out, err = byMode(ctx, in, routes); err != nil {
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
		if len(in.Detections) > 0 && sent.Above(privacy.ClassInternal) {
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
