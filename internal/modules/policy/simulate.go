package policy

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/policy/dbgen"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
)

// The decisions an event records, as the gateway names them.
const (
	outcomeAllowed   = "allowed"
	outcomeMasked    = "masked"
	outcomeKeptLocal = "kept_local"
	outcomeBlocked   = "blocked"
	outcomeLogged    = "logged_only"
)

// maxSampleBytes bounds the text of a test.
const maxSampleBytes = 32 << 10

type simulateBody struct {
	ApplicationID uuid.UUID `json:"application_id"`
	Text          string    `json:"text"`
}

type countView struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// simulateView is what a test shows. TransformedText goes to the caller only.
type simulateView struct {
	DataClass       string      `json:"data_class"`
	Detections      []countView `json:"detections"`
	Decision        string      `json:"decision"`
	MatchedRules    []string    `json:"matched_rules"`
	TargetModel     *string     `json:"target_model"`
	TransformedText *string     `json:"transformed_text"`
}

// compileWith builds the policies as they would be with yaml in place of the
// default set. Other sets stay as they are.
func (s *service) compileWith(ctx context.Context, source string) (*compiled, error) {
	rows, err := s.store.load(ctx)
	if err != nil {
		return nil, fmt.Errorf("policy: load: %w", err)
	}
	var sources []string
	replaced := false
	for _, row := range rows {
		if row.Name == defaultSet {
			sources, replaced = append(sources, source), true
			continue
		}
		sources = append(sources, row.SourceYaml)
	}
	if !replaced {
		sources = slices.Insert(sources, 0, source)
	}
	var rules []rule
	for _, src := range sources {
		doc, problems := parse([]byte(src))
		if len(problems) > 0 {
			return nil, &ValidationError{problems}
		}
		rules = append(rules, doc.Policies...)
	}
	return compile(ctx, rules)
}

// draftText returns the saved draft of the default set, if there is one.
func (s *service) draftText(ctx context.Context) (string, bool, error) {
	draft, err := dbgen.New(s.deps.DB.Pool).GetDraftPolicyVersion(ctx, defaultSet)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("policy: read draft: %w", err)
	}
	return draft.SourceYaml, true, nil
}

// simulate shows what Weir would do with a sample text. It uses the saved
// draft when there is one, else the active policies. Nothing is sent to a
// model and nothing is stored.
func (s *service) simulate(ctx context.Context, body simulateBody) (simulateView, error) {
	switch {
	case body.Text == "":
		return simulateView{}, invalidError{"text": "Enter a sample text"}
	case len(body.Text) > maxSampleBytes:
		return simulateView{}, invalidError{"text": "Use at most 32 KB"}
	}
	app, err := s.deps.Apps.Summary(ctx, body.ApplicationID)
	if errors.Is(err, apps.ErrApplicationNotFound) {
		return simulateView{}, errNoApplication
	}
	if err != nil {
		return simulateView{}, fmt.Errorf("policy: read application: %w", err)
	}

	var policies *compiled
	if source, ok, err := s.draftText(ctx); err != nil {
		return simulateView{}, err
	} else if ok {
		policies, err = s.compileWith(ctx, source)
		if err != nil {
			return simulateView{}, err
		}
	} else if policies, err = s.store.active(ctx); err != nil {
		return simulateView{}, err
	}

	target, err := s.target(ctx, app)
	if err != nil {
		return simulateView{}, err
	}
	found, err := s.deps.Privacy.Scan(ctx, []string{body.Text})
	if err != nil {
		return simulateView{}, fmt.Errorf("policy: scan: %w", err)
	}
	classified, err := s.deps.Privacy.Classify(ctx, found, "")
	if err != nil {
		return simulateView{}, fmt.Errorf("policy: classify: %w", err)
	}
	if classified.Class == "" {
		classified.Class = privacy.ClassPublic
	}

	in := Input{
		Direction: DirectionInput, DataClass: string(classified.Class), Application: app.Name, Mode: app.Mode,
		Detections: classified.Types, MaxClass: string(privacy.ClassRestricted),
		Posture:     Posture{ZeroRetention: "not_set", TrainingUse: "unknown"},
		CheckFailed: len(found.Failed) > 0,
	}
	if target != nil {
		m := target.Primary
		in.ProviderKind, in.Provider, in.MaxClass = m.ProviderKind, m.ProviderSlug, m.MaxClass
		in.Posture = Posture{ZeroRetention: m.ZeroRetention, TrainingUse: m.TrainingUse}
	}
	rt := &routes{catalog: s.deps.Catalog}
	verdict, err := s.decide(ctx, policies, in, rt)
	if err != nil {
		return simulateView{}, err
	}

	var spans []privacy.Span
	if len(found.Texts) > 0 {
		spans = found.Texts[0]
	}
	out := simulateView{
		DataClass: string(classified.Class), Detections: countSpans(found), MatchedRules: verdict.MatchedRules,
	}
	if out.MatchedRules == nil {
		out.MatchedRules = []string{}
	}
	local := target != nil && target.Primary.ZeroRetention == zeroRetentionLocal
	model := target
	if verdict.Action == ActionRoute {
		if model, err = s.deps.Catalog.Resolve(ctx, verdict.TargetRoute); err != nil {
			return simulateView{}, fmt.Errorf("policy: resolve target route: %w", err)
		}
		local = model.Primary.ZeroRetention == zeroRetentionLocal
	}
	out.Decision = outcomeOf(verdict.Action, string(classified.Class), verdict.hidesAny(classified.Types), local)
	if model != nil && verdict.Action != ActionBlock {
		name := model.Primary.DisplayName
		if name == "" {
			name = model.Primary.Slug
		}
		out.TargetModel = &name
	}
	switch verdict.Action {
	case ActionBlock:
	case ActionTokenize, ActionMask:
		secret := make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return simulateView{}, fmt.Errorf("policy: token secret: %w", err)
		}
		how := func(kind string) string {
			switch verdict.For(kind) {
			case ActionTokenize:
				return privacy.HideTokenize
			case ActionMask:
				return privacy.HideMask
			}
			return ""
		}
		text := privacy.Hide(body.Text, spans, how, secret, privacy.Mapping{})
		out.TransformedText = &text
	default:
		text := body.Text
		out.TransformedText = &text
	}
	return out, nil
}

// target resolves the route the application uses by default, else the first
// route that can be served. It is nil when there is none.
func (s *service) target(ctx context.Context, app apps.Summary) (*catalog.Target, error) {
	name := ""
	if app.DefaultRouteID != nil {
		var err error
		if name, err = s.deps.Catalog.RouteName(ctx, *app.DefaultRouteID); err != nil {
			return nil, fmt.Errorf("policy: default route: %w", err)
		}
	}
	if name == "" {
		names, err := s.deps.Catalog.RouteNames(ctx)
		if err != nil {
			return nil, fmt.Errorf("policy: list routes: %w", err)
		}
		if len(names) == 0 {
			return nil, nil
		}
		name = names[0]
	}
	target, err := s.deps.Catalog.Resolve(ctx, name)
	if errors.Is(err, catalog.ErrRouteNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("policy: resolve route: %w", err)
	}
	return target, nil
}

// countSpans counts what was found by type. A type that only nested inside a
// longer span still counts.
func countSpans(found privacy.ScanResult) []countView {
	// Nested spans repeat a value that a longer span covers, so only a type
	// without a span of its own is counted from them.
	direct, nested := map[string]int{}, map[string]int{}
	for _, spans := range found.Texts {
		for _, sp := range spans {
			direct[sp.Type]++
		}
	}
	for _, spans := range found.Nested {
		for _, sp := range spans {
			nested[sp.Type]++
		}
	}
	out := []countView{}
	for t, n := range direct {
		out = append(out, countView{Type: t, Count: n})
	}
	for t, n := range nested {
		if direct[t] == 0 {
			out = append(out, countView{Type: t, Count: n})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Type < out[j].Type })
	return out
}

// outcomeOf names the decision an event records for an action (plan 8.4). It
// follows the gateway: only data that was changed counts as masked, and a
// request that stays on a local model counts as kept local when it is
// restricted or was moved there.
func outcomeOf(action, class string, detected, local bool) string {
	switch action {
	case ActionBlock:
		return outcomeBlocked
	case ActionLoggedOnly:
		return outcomeLogged
	case ActionTokenize, ActionMask:
		if detected {
			return outcomeMasked
		}
		return outcomeAllowed
	case ActionRoute:
		if local {
			return outcomeKeptLocal
		}
	case ActionAllow:
		if local && class == string(privacy.ClassRestricted) {
			return outcomeKeptLocal
		}
	}
	return outcomeAllowed
}

type changeView struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Count int64  `json:"count"`
}

type impactView struct {
	Evaluated int64        `json:"evaluated"`
	Changed   int64        `json:"changed"`
	Changes   []changeView `json:"changes"`
}

// impact judges the requests of the last 24 hours twice, by the active policies
// and by the draft, and counts how the decisions differ. It reads the classes
// and detector types the events stored, never any text.
func (s *service) impact(ctx context.Context) (impactView, error) {
	source, ok, err := s.draftText(ctx)
	if err != nil {
		return impactView{}, err
	}
	if !ok {
		return impactView{}, errNoDraft
	}
	draft, err := s.compileWith(ctx, source)
	if err != nil {
		return impactView{}, err
	}
	active, err := s.store.active(ctx)
	if err != nil {
		return impactView{}, err
	}
	shapes, err := s.deps.Traffic.RequestShapes24h(ctx)
	if err != nil {
		return impactView{}, fmt.Errorf("policy: read traffic: %w", err)
	}

	var ids []uuid.UUID
	for _, sh := range shapes {
		if !slices.Contains(ids, sh.ApplicationID) {
			ids = append(ids, sh.ApplicationID)
		}
	}
	names := map[uuid.UUID]string{}
	if len(ids) > 0 {
		if names, _, err = s.deps.Apps.Names(ctx, ids, nil); err != nil {
			return impactView{}, fmt.Errorf("policy: name applications: %w", err)
		}
	}

	rt := &routes{catalog: s.deps.Catalog}
	targets := map[string]*catalog.Target{}
	type pair struct{ from, to string }
	tally := map[pair]int64{}
	out := impactView{Changes: []changeView{}}
	for _, sh := range shapes {
		target, seen := targets[sh.Route]
		if !seen {
			target, err = s.deps.Catalog.Resolve(ctx, sh.Route)
			if errors.Is(err, catalog.ErrRouteNotFound) {
				target, err = nil, nil
			}
			if err != nil {
				return impactView{}, fmt.Errorf("policy: resolve route: %w", err)
			}
			targets[sh.Route] = target
		}
		if target == nil {
			continue // the route is gone, so there is nothing to judge it by
		}
		m := target.Primary
		in := Input{
			Direction: DirectionInput, DataClass: sh.DataClass, Application: names[sh.ApplicationID], Mode: sh.Mode,
			Detections: sh.Types, ProviderKind: m.ProviderKind, Provider: m.ProviderSlug, MaxClass: m.MaxClass,
			Posture: Posture{ZeroRetention: m.ZeroRetention, TrainingUse: m.TrainingUse},
		}
		var results [2]string
		for i, set := range []*compiled{active, draft} {
			verdict, err := s.decide(ctx, set, in, rt)
			if err != nil {
				return impactView{}, err
			}
			local := m.ZeroRetention == zeroRetentionLocal
			if verdict.Action == ActionRoute {
				if local, err = rt.isLocal(ctx, verdict.TargetRoute); err != nil {
					return impactView{}, err
				}
			}
			results[i] = outcomeOf(verdict.Action, sh.DataClass, verdict.hidesAny(sh.Types), local)
		}
		out.Evaluated += sh.Count
		if results[0] != results[1] {
			out.Changed += sh.Count
			tally[pair{results[0], results[1]}] += sh.Count
		}
	}
	for p, n := range tally {
		out.Changes = append(out.Changes, changeView{From: p.from, To: p.to, Count: n})
	}
	sort.Slice(out.Changes, func(i, j int) bool {
		a, b := out.Changes[i], out.Changes[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.From+a.To < b.From+b.To
	})
	return out, nil
}

// isLocal says whether a route starts with a model that runs locally.
func (r *routes) isLocal(ctx context.Context, name string) (bool, error) {
	list, err := r.list(ctx)
	if err != nil {
		return false, err
	}
	for _, route := range list {
		if route.Route == name {
			return route.ZeroRetention == zeroRetentionLocal, nil
		}
	}
	return false, nil
}
