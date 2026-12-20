package policy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/policy/dbgen"
)

type fakeCatalog struct {
	catalog.Service
	routes []catalog.RouteModel
	err    error
}

func (f fakeCatalog) Routes(context.Context) ([]catalog.RouteModel, error) { return f.routes, f.err }

func (f fakeCatalog) RouteNames(context.Context) ([]string, error) {
	var names []string
	for _, r := range f.routes {
		names = append(names, r.Route)
	}
	return names, f.err
}

// Routes by name: a cloud one that sorts first, a local one too small for
// restricted data, and a local one that takes everything.
var testRoutes = []catalog.RouteModel{
	{Route: "a_cloud", MaxClass: "restricted", ZeroRetention: "enabled"},
	{Route: "b_local_small", MaxClass: "confidential", ZeroRetention: "local_only"},
	{Route: "c_local", MaxClass: "restricted", ZeroRetention: "local_only"},
}

// evaluatorOf serves the given policy file, without a database.
func evaluatorOf(t testing.TB, source string, routes []catalog.RouteModel) *service {
	t.Helper()
	return &service{
		deps: Deps{Catalog: fakeCatalog{routes: routes}},
		store: &store{load: func(context.Context) ([]dbgen.ListActivePoliciesRow, error) {
			return []dbgen.ListActivePoliciesRow{{Name: defaultSet, Version: 7, SourceYaml: source}}, nil
		}},
	}
}

func evaluate(t testing.TB, s *service, in Input) Decision {
	t.Helper()
	d, err := s.Evaluate(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func summary(d Decision) string {
	return strings.TrimSuffix(d.Action+" "+d.TargetRoute+d.Code, " ")
}

// TestModeRules holds every row of the table in plan 8.4.
func TestModeRules(t *testing.T) {
	s := evaluatorOf(t, "policies: []", testRoutes)
	cloud := func(mode, class, maxClass string) Input {
		in := Input{Mode: mode, DataClass: class, MaxClass: maxClass, Posture: Posture{ZeroRetention: "not_set"}}
		if class != "public" {
			in.Detections = []string{"EMAIL"}
		}
		return in
	}
	// The class comes from the header alone, so nothing can be tokenized.
	declared := func(in Input) Input {
		in.DeclaredClass, in.Detections = in.DataClass, nil
		return in
	}
	with := func(in Input, retention string) Input {
		in.Posture.ZeroRetention = retention
		return in
	}
	failed := func(in Input) Input {
		in.CheckFailed = true
		return in
	}
	output := func(in Input) Input {
		in.Direction = DirectionOutput
		return in
	}
	for name, tt := range map[string]struct {
		in   Input
		want string
	}{
		"monitor public":   {cloud("monitor", "public", "public"), "allow"},
		"balanced public":  {cloud("balanced", "public", "public"), "allow"},
		"strict internal":  {cloud("strict", "internal", "internal"), "allow"},
		"internal too low": {cloud("balanced", "internal", "public"), "block model_not_allowed_for_data"},

		"monitor confidential":           {cloud("monitor", "confidential", "confidential"), "logged_only"},
		"balanced confidential":          {cloud("balanced", "confidential", "confidential"), "tokenize"},
		"balanced confidential, small":   {cloud("balanced", "confidential", "internal"), "tokenize"},
		"monitor confidential, small":    {cloud("monitor", "confidential", "internal"), "block model_not_allowed_for_data"},
		"balanced, public only model":    {cloud("balanced", "confidential", "public"), "block model_not_allowed_for_data"},
		"strict, zero retention":         {with(cloud("strict", "confidential", "confidential"), "enabled"), "tokenize"},
		"strict, local":                  {with(cloud("strict", "confidential", "confidential"), "local_only"), "tokenize"},
		"strict, retention not set":      {cloud("strict", "confidential", "confidential"), "route b_local_small"},
		"strict, retention not offered":  {with(cloud("strict", "confidential", "restricted"), "not_available"), "route b_local_small"},
		"strict, small model, no option": {cloud("strict", "confidential", "internal"), "route b_local_small"},

		"monitor restricted":            {cloud("monitor", "restricted", "restricted"), "logged_only"},
		"monitor restricted, small":     {cloud("monitor", "restricted", "confidential"), "block model_not_allowed_for_data"},
		"balanced restricted":           {cloud("balanced", "restricted", "restricted"), "route c_local"},
		"strict restricted":             {cloud("strict", "restricted", "restricted"), "route c_local"},
		"restricted, already local":     {with(cloud("strict", "restricted", "restricted"), "local_only"), "allow"},
		"restricted, local but too low": {with(cloud("balanced", "restricted", "confidential"), "local_only"), "route c_local"},
		"unknown mode is strict":        {cloud("", "confidential", "confidential"), "route b_local_small"},

		"monitor, check failed":        {failed(cloud("monitor", "public", "public")), "allow"},
		"balanced, check failed":       {failed(cloud("balanced", "public", "public")), "allow"},
		"balanced, failed with a find": {failed(cloud("balanced", "confidential", "confidential")), "tokenize"},
		"strict, check failed":         {failed(cloud("strict", "public", "public")), "block privacy_check_unavailable"},

		"declared, model allows it":       {declared(cloud("balanced", "confidential", "confidential")), "tokenize"},
		"declared, model too low":         {declared(cloud("balanced", "confidential", "internal")), "block model_not_allowed_for_data"},
		"declared, strict zero retention": {declared(with(cloud("strict", "confidential", "internal"), "enabled")), "block model_not_allowed_for_data"},
		"declared above what was found": {func() Input {
			in := cloud("balanced", "confidential", "internal")
			in.DeclaredClass = "confidential"
			return in
		}(), "block model_not_allowed_for_data"},
		"unknown class is restricted": {cloud("strict", "Restricted", "restricted"), "route c_local"},
		"empty class is restricted":   {cloud("balanced", "", "restricted"), "route c_local"},

		"monitor output":  {output(cloud("monitor", "restricted", "public")), "logged_only"},
		"balanced output": {output(cloud("balanced", "confidential", "public")), "tokenize"},
		"strict output":   {output(cloud("strict", "restricted", "public")), "tokenize"},
	} {
		d := evaluate(t, s, tt.in)
		if got := summary(d); got != tt.want || d.Version != 7 {
			t.Errorf("%s: %q version %d, want %q", name, got, d.Version, tt.want)
		}
		warned := slices.Contains(d.Warnings, WarningCheckFailed)
		if want := tt.in.CheckFailed && d.Action != ActionBlock; warned != want {
			t.Errorf("%s: warnings %v", name, d.Warnings)
		}
	}

	// Without a local route restricted data is blocked.
	alone := evaluatorOf(t, "policies: []", testRoutes[:1])
	if got := summary(evaluate(t, alone, cloud("balanced", "restricted", "restricted"))); got != "block blocked_by_policy" {
		t.Errorf("no local route: %q", got)
	}
	if got := summary(evaluate(t, alone, cloud("strict", "confidential", "confidential"))); got != "block blocked_by_policy" {
		t.Errorf("strict without a local route: %q", got)
	}
	broken := evaluatorOf(t, "policies: []", nil)
	broken.deps.Catalog = fakeCatalog{err: errors.New("down")}
	if _, err := broken.Evaluate(context.Background(), cloud("balanced", "restricted", "restricted")); err == nil {
		t.Error("decided without the routes")
	}
}

const testPolicies = `
policies:
  - {name: allow_support, when: {application: [support]}, then: {action: allow}}
  - {name: mask_email, when: {detection: [EMAIL]}, then: {action: mask}}
  - {name: tokenize_phone, when: {detection: [PHONE, EMAIL]}, then: {action: tokenize}}
  - {name: keep_health_local, when: {detection: [HEALTH_TERMS]}, then: {action: route, target: c_local}}
  - {name: keep_cards_small, when: {detection: [CREDIT_CARD]}, then: {action: route, target: b_local_small}}
  - {name: no_keys, when: {detection: [SECRET_API_KEY]}, then: {action: block, message: "No credentials"}}
  - {name: no_keys_either, when: {detection: [SECRET_API_KEY]}, then: {action: block, message: "Second"}}
  - name: cloud_without_retention
    when:
      data_class: [restricted]
      provider_kind: [openai]
      provider: [openai]
      provider_posture: { zero_retention: [not_set, not_available], training_use: [unknown] }
    then: {action: block}
  - {name: output_only, when: {direction: output, application: [support]}, then: {action: mask}}
`

func TestPolicies(t *testing.T) {
	s := evaluatorOf(t, testPolicies, testRoutes)
	base := Input{
		Mode: "balanced", DataClass: "confidential", MaxClass: "restricted", Application: "claims",
		ProviderKind: "openai", Provider: "openai", Posture: Posture{ZeroRetention: "not_set", TrainingUse: "unknown"},
	}
	change := func(edit func(*Input), detections ...string) Input {
		in := base
		in.Detections = detections
		if edit != nil {
			edit(&in)
		}
		return in
	}
	for name, tt := range map[string]struct {
		in      Input
		want    string
		matched int
	}{
		"no match, mode decides": {change(nil, "IBAN"), "tokenize", 0},
		"tokenize beats mask":    {change(nil, "EMAIL"), "tokenize", 2},
		"tokenize beats allow":   {change(func(in *Input) { in.Application = "support" }, "PHONE"), "tokenize", 2},
		"allow alone":            {change(func(in *Input) { in.Application = "support" }), "allow", 1},
		"route beats tokenize":   {change(nil, "EMAIL", "HEALTH_TERMS"), "route c_local", 3},
		"block beats route":      {change(nil, "HEALTH_TERMS", "SECRET_API_KEY"), "block blocked_by_policy", 3},
		"route above max class":  {change(func(in *Input) { in.DataClass = "restricted"; in.Provider = "azure" }, "CREDIT_CARD"), "block model_not_allowed_for_data", 1},
		"all conditions hold":    {change(func(in *Input) { in.DataClass = "restricted" }), "block blocked_by_policy", 1},
		"one condition does not": {change(func(in *Input) { in.DataClass = "restricted"; in.Posture.TrainingUse = "no" }), "route c_local", 0},
		"other provider":         {change(func(in *Input) { in.DataClass = "restricted"; in.Provider = "azure" }), "route c_local", 0},
		"output": {change(func(in *Input) {
			in.Direction, in.Application = DirectionOutput, "support"
		}, "SECRET_API_KEY"), "mask", 1},
	} {
		d := evaluate(t, s, tt.in)
		if got := summary(d); got != tt.want || len(d.MatchedRules) != tt.matched {
			t.Errorf("%s: %q %v, want %q", name, got, d.MatchedRules, tt.want)
		}
	}
	// Of equal actions the first in the file wins.
	if d := evaluate(t, s, change(nil, "SECRET_API_KEY")); d.Message != "No credentials" {
		t.Errorf("message %q", d.Message)
	}
	// A route that is gone receives nothing.
	gone := evaluatorOf(t, testPolicies, testRoutes[:2])
	if got := summary(evaluate(t, gone, change(nil, "HEALTH_TERMS"))); got != "block model_not_allowed_for_data" {
		t.Errorf("route gone: %q", got)
	}
}

func TestValidation(t *testing.T) {
	for name, tt := range map[string]struct{ source, field string }{
		"not yaml":      {"policies: [SENSITIVE", "file"},
		"unknown field": {"policies: [{name: a, SENSITIVE: 1, then: {action: allow}}]", "file"},
		"two documents": {"policies: []\n---\npolicies: []\n", "file"},
		"null list":     {"policies: [{name: a, when: {detection: }, then: {action: allow}}]", "when.detection"},
		"null when":     {"policies:\n  - name: a\n    when:\n    then: {action: allow}\n", "when"},
		"null class":    {"policies:\n  - name: a\n    when:\n      data_class:\n      # - restricted\n    then: {action: allow}\n", "when.data_class"},
		"empty posture": {"policies: [{name: a, when: {provider_posture: {}}, then: {action: allow}}]", "when.provider_posture"},
		"null retention": {
			"policies: [{name: a, when: {provider_posture: {zero_retention: ~}}, then: {action: allow}}]",
			"when.provider_posture.zero_retention",
		},
		"no name":         {"policies: [{then: {action: allow}}]", "name"},
		"bad name":        {"policies: [{name: SENSITIVE, then: {action: allow}}]", "name"},
		"repeated name":   {"policies: [{name: a, then: {action: allow}}, {name: a, then: {action: allow}}]", "name"},
		"no action":       {"policies: [{name: a}]", "then.action"},
		"logged only":     {"policies: [{name: a, then: {action: logged_only}}]", "then.action"},
		"route no target": {"policies: [{name: a, then: {action: route}}]", "then.target"},
		"target no route": {"policies: [{name: a, then: {action: block, target: c_local}}]", "then.target"},
		"direction":       {"policies: [{name: a, when: {direction: SENSITIVE}, then: {action: allow}}]", "when.direction"},
		"class":           {"policies: [{name: a, when: {data_class: [SENSITIVE]}, then: {action: allow}}]", "when.data_class"},
		"empty list":      {"policies: [{name: a, when: {data_class: []}, then: {action: allow}}]", "when.data_class"},
		"empty detection": {"policies: [{name: a, when: {detection: []}, then: {action: allow}}]", "when.detection"},
		"provider kind":   {"policies: [{name: a, when: {provider_kind: [SENSITIVE]}, then: {action: allow}}]", "when.provider_kind"},
		"posture": {
			"policies: [{name: a, when: {provider_posture: {zero_retention: [SENSITIVE]}}, then: {action: allow}}]",
			"when.provider_posture.zero_retention",
		},
	} {
		_, problems := parse([]byte(tt.source))
		if len(problems) != 1 || problems[0].Field != tt.field {
			t.Errorf("%s: %v", name, problems)
			continue
		}
		if text := (&ValidationError{problems}).Error(); strings.Contains(text, "SENSITIVE") {
			t.Errorf("%s quotes the file: %s", name, text)
		}
	}
	doc, problems := parse([]byte("policies: [{name: a, when: {detection: [EMAIL, GHOST]}, then: {action: route, target: nowhere}}]"))
	if problems != nil {
		t.Fatal(problems)
	}
	if got := check(doc, []string{"EMAIL"}, []string{"c_local"}); len(got) != 2 || got[0].Field != "when.detection" || got[1].Field != "then.target" {
		t.Errorf("%v", got)
	}
}

func TestExampleFile(t *testing.T) {
	source, err := os.ReadFile("../../../policies/examples/default.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, problems := parse(source)
	if problems != nil || len(doc.Policies) == 0 {
		t.Fatalf("%v", problems)
	}
	if got := check(doc, []string{"SECRET_API_KEY", "PRIVATE_KEY", "DB_CONNECTION"}, nil); got != nil {
		t.Errorf("%v", got)
	}
}

func TestReload(t *testing.T) {
	source, version, fail := "policies: []", int32(1), false
	s := evaluatorOf(t, "", testRoutes)
	s.store.load = func(context.Context) ([]dbgen.ListActivePoliciesRow, error) {
		if fail {
			return nil, errors.New("down")
		}
		return []dbgen.ListActivePoliciesRow{{Name: defaultSet, Version: version, SourceYaml: source}}, nil
	}
	in := Input{Mode: "balanced", DataClass: "public", MaxClass: "public"}
	fail = true
	if _, err := s.Evaluate(context.Background(), in); err == nil {
		t.Fatal("decided without policies")
	}
	fail = false
	if got := summary(evaluate(t, s, in)); got != "allow" {
		t.Fatalf("%q", got)
	}
	source, version = "policies: [{name: stop, then: {action: block}}]", 2
	if _, err := s.store.reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if d := evaluate(t, s, in); d.Action != ActionBlock || d.Version != 2 {
		t.Errorf("%+v", d)
	}
	// A failed or broken reload keeps what was there.
	source, version = "policies: [SENSITIVE", 3
	if _, err := s.store.reload(context.Background()); err == nil {
		t.Error("a broken version was accepted")
	}
	fail = true
	_, _ = s.store.reload(context.Background())
	if d := evaluate(t, s, in); d.Action != ActionBlock || d.Version != 2 {
		t.Errorf("%+v", d)
	}
}

func fiftyPolicies() string {
	var b strings.Builder
	b.WriteString("policies:\n")
	for i := range 50 {
		fmt.Fprintf(&b, "  - {name: rule_%d, when: {detection: [EMAIL, PHONE], data_class: [confidential], application: [app_%d], provider_posture: {zero_retention: [not_set]}}, then: {action: tokenize}}\n", i, i%5)
	}
	return b.String()
}

var benchInput = Input{
	Mode: "balanced", DataClass: "confidential", MaxClass: "restricted", Application: "app_1",
	Detections: []string{"EMAIL"}, Posture: Posture{ZeroRetention: "not_set"},
}

// evaluationTimes returns the times of n evaluations, sorted.
func evaluationTimes(t testing.TB, s *service, n int) []time.Duration {
	times := make([]time.Duration, n)
	for i := range times {
		start := time.Now()
		evaluate(t, s, benchInput)
		times[i] = time.Since(start)
	}
	slices.Sort(times)
	return times
}

// TestEvaluationTime guards the target of plan T23, p95 under 1 ms for 50
// policies. Other tests share the machine, so it checks the median of the best
// round. BenchmarkEvaluate50 reports the p95.
func TestEvaluationTime(t *testing.T) {
	s := evaluatorOf(t, fiftyPolicies(), testRoutes)
	evaluate(t, s, benchInput) // compile first
	best := time.Hour
	for range 5 {
		best = min(best, evaluationTimes(t, s, 100)[50])
		if best < time.Millisecond {
			return
		}
	}
	t.Errorf("median is %v", best)
}

func BenchmarkEvaluate50(b *testing.B) {
	s := evaluatorOf(b, fiftyPolicies(), testRoutes)
	evaluate(b, s, benchInput)
	b.ResetTimer()
	times := evaluationTimes(b, s, b.N)
	b.ReportMetric(float64(times[len(times)*95/100].Microseconds()), "p95-us")
}

// TestScopedPolicies holds what a policy about detections does: it governs those
// types alone, and the rest of the request follows the mode.
func TestScopedPolicies(t *testing.T) {
	const phoneOnly = `
policies:
  - {name: mask_phone, when: {detection: [PHONE]}, then: {action: mask}}
`
	const phoneAndEmail = `
policies:
  - {name: mask_phone, when: {detection: [PHONE]}, then: {action: mask}}
  - {name: keep_email, when: {detection: [EMAIL]}, then: {action: allow}}
`
	input := func(mode, class, maxClass string, detections ...string) Input {
		return Input{
			Mode: mode, DataClass: class, MaxClass: maxClass, Detections: detections,
			Posture: Posture{ZeroRetention: "not_set", TrainingUse: "unknown"},
		}
	}
	type effect struct{ phone, email string }
	for name, tt := range map[string]struct {
		policies string
		in       Input
		action   string
		want     effect
		matched  []string
	}{
		"phone only": {
			phoneOnly, input("balanced", "confidential", "restricted", "PHONE"),
			"mask", effect{phone: "mask"}, []string{"mask_phone"},
		},
		"the rest follows the mode": {
			phoneOnly, input("balanced", "confidential", "restricted", "PHONE", "EMAIL"),
			"tokenize", effect{phone: "mask", email: "tokenize"}, []string{"mask_phone"},
		},
		"strict relaxes only the phone": {
			phoneOnly, input("strict", "confidential", "restricted", "PHONE"),
			"mask", effect{phone: "mask"}, []string{"mask_phone"},
		},
		"monitor hides only the phone": {
			phoneOnly, input("monitor", "confidential", "restricted", "PHONE", "EMAIL"),
			"mask", effect{phone: "mask", email: "logged_only"}, []string{"mask_phone"},
		},
		"a declared class is not covered": {
			phoneOnly, func() Input {
				in := input("balanced", "confidential", "restricted", "PHONE")
				in.DeclaredClass = "confidential"
				return in
			}(),
			"tokenize", effect{phone: "mask"}, []string{"mask_phone"},
		},
		"an unrelated policy changes nothing": {
			phoneOnly, input("balanced", "confidential", "restricted", "EMAIL"),
			"tokenize", effect{email: "tokenize"}, nil,
		},
		"both about a type, stronger wins": {
			`
policies:
  - {name: mask_email, when: {detection: [EMAIL]}, then: {action: mask}}
  - {name: tokenize_email, when: {detection: [EMAIL]}, then: {action: tokenize}}
`, input("balanced", "confidential", "restricted", "EMAIL"),
			"tokenize", effect{email: "tokenize"}, []string{"mask_email", "tokenize_email"},
		},
		"all covered, one left in the clear": {
			phoneAndEmail, input("balanced", "confidential", "restricted", "PHONE", "EMAIL"),
			"mask", effect{phone: "mask", email: "allow"}, []string{"mask_phone", "keep_email"},
		},
	} {
		d := evaluate(t, evaluatorOf(t, tt.policies, testRoutes), tt.in)
		// Only the types that are in the request are asked about.
		var got effect
		if slices.Contains(tt.in.Detections, "PHONE") {
			got.phone = d.For("PHONE")
		}
		if slices.Contains(tt.in.Detections, "EMAIL") {
			got.email = d.For("EMAIL")
		}
		if d.Action != tt.action || got != tt.want || !slices.Equal(d.MatchedRules, tt.matched) {
			t.Errorf("%s: %s %+v matched %v, want %s %+v matched %v", name, d.Action, got, d.MatchedRules, tt.action, tt.want, tt.matched)
		}
	}

	t.Run("a request goes one way", func(t *testing.T) {
		// A card is restricted, so the mode keeps the request local, and the
		// phone policy does not change that.
		d := evaluate(t, evaluatorOf(t, phoneOnly, testRoutes), input("balanced", "restricted", "restricted", "PHONE", "CREDIT_CARD"))
		if summary(d) != "route c_local" || len(d.Overrides) != 0 {
			t.Errorf("%s %v", summary(d), d.Overrides)
		}
	})

	t.Run("a block still blocks the whole request", func(t *testing.T) {
		source := `
policies:
  - {name: mask_phone, when: {detection: [PHONE]}, then: {action: mask}}
  - {name: no_keys, when: {detection: [SECRET_API_KEY]}, then: {action: block, message: "No credentials"}}
`
		d := evaluate(t, evaluatorOf(t, source, testRoutes), input("balanced", "confidential", "restricted", "PHONE", "SECRET_API_KEY"))
		if summary(d) != "block blocked_by_policy" || len(d.Overrides) != 0 {
			t.Errorf("%s %v", summary(d), d.Overrides)
		}
	})

	t.Run("a whole request policy covers the other types", func(t *testing.T) {
		source := `
policies:
  - {name: mask_phone, when: {detection: [PHONE]}, then: {action: tokenize}}
  - {name: support_allows, when: {application: [support]}, then: {action: allow}}
`
		in := input("balanced", "confidential", "restricted", "PHONE", "EMAIL")
		in.Application = "support"
		d := evaluate(t, evaluatorOf(t, source, testRoutes), in)
		if d.Action != "tokenize" || d.For("PHONE") != "tokenize" || d.For("EMAIL") != "allow" {
			t.Errorf("%s phone %s email %s", d.Action, d.For("PHONE"), d.For("EMAIL"))
		}
	})

	t.Run("data left in the clear keeps its class", func(t *testing.T) {
		// The model takes internal data. Hiding the phone is not enough when the
		// email stays, so the model may not have it.
		in := input("balanced", "confidential", "internal", "PHONE", "EMAIL")
		if got := summary(evaluate(t, evaluatorOf(t, phoneAndEmail, testRoutes), in)); got != "block model_not_allowed_for_data" {
			t.Errorf("email kept: %q", got)
		}
		if got := summary(evaluate(t, evaluatorOf(t, phoneOnly, testRoutes), in)); got != "tokenize" {
			t.Errorf("all hidden: %q", got)
		}
	})
}
