package policy

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/modules/reporting"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

type simCatalog struct{ fakeCatalog }

func (simCatalog) RouteName(context.Context, uuid.UUID) (string, error) { return "main", nil }

func (simCatalog) Resolve(_ context.Context, name string) (*catalog.Target, error) {
	if name != "main" {
		return nil, catalog.ErrRouteNotFound
	}
	return &catalog.Target{Name: name, Primary: catalog.ModelTarget{
		Slug: "sonnet", DisplayName: "Claude Sonnet", MaxClass: "restricted", ZeroRetention: "enabled", TrainingUse: "no",
		ProviderKind: "anthropic", ProviderSlug: "anthropic",
	}}, nil
}

type simApps struct {
	apps.Service
	id uuid.UUID
}

func (a simApps) Summary(_ context.Context, id uuid.UUID) (apps.Summary, error) {
	if id != a.id {
		return apps.Summary{}, apps.ErrApplicationNotFound
	}
	route := uuid.New()
	return apps.Summary{Name: "support", Mode: ModeBalanced, DefaultRouteID: &route}, nil
}

func (a simApps) Names(context.Context, []uuid.UUID, []uuid.UUID) (map[uuid.UUID]string, map[uuid.UUID]apps.KeyLabel, error) {
	return map[uuid.UUID]string{a.id: "support"}, nil, nil
}

// simPrivacy finds an e-mail address written as "a@b.co".
type simPrivacy struct{ privacy.Service }

func (simPrivacy) Scan(_ context.Context, texts []string) (privacy.ScanResult, error) {
	out := privacy.ScanResult{Texts: make([][]privacy.Span, len(texts)), Nested: make([][]privacy.Span, len(texts))}
	for i, text := range texts {
		if at := strings.Index(text, "a@b.co"); at >= 0 {
			out.Texts[i] = []privacy.Span{{Type: "EMAIL", Start: at, End: at + len("a@b.co")}}
		}
	}
	return out, nil
}

func (simPrivacy) Classify(_ context.Context, result privacy.ScanResult, _ privacy.DataClass) (privacy.Classification, error) {
	if len(result.Texts[0]) == 0 {
		return privacy.Classification{Class: privacy.ClassPublic}, nil
	}
	return privacy.Classification{Class: privacy.ClassConfidential, Types: []string{"EMAIL"}}, nil
}

func (simPrivacy) Types(context.Context) ([]string, error) { return []string{"EMAIL"}, nil }

func (simPrivacy) Tokenize(text string, spans []privacy.Span, _ []byte, _ privacy.Mapping) string {
	return strings.Replace(text, text[spans[0].Start:spans[0].End], "<<EMAIL_1>>", 1)
}

type simTraffic struct {
	reporting.Service
	shapes []reporting.RequestShape
}

func (t simTraffic) RequestShapes24h(context.Context) ([]reporting.RequestShape, error) {
	return t.shapes, nil
}

const (
	blockEmail = "policies:\n  - name: block_email\n    when:\n      detection: [EMAIL]\n    then:\n      action: block\n"
	maskEmail  = "policies:\n  - name: mask_email\n    when:\n      detection: [EMAIL]\n    then:\n      action: mask\n"
)

func TestDraftSimulateAndImpact(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	noRedis, err := cache.Open("redis://127.0.0.1:1", prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	app := uuid.New()
	shapes := []reporting.RequestShape{
		{ApplicationID: app, Mode: ModeBalanced, Route: "main", DataClass: "confidential", Types: []string{"EMAIL"}, Count: 5},
		{ApplicationID: app, Mode: ModeBalanced, Route: "main", DataClass: "public", Count: 3},
		{ApplicationID: app, Mode: ModeBalanced, Route: "gone", DataClass: "public", Count: 9},
	}
	svc := New(Deps{
		DB: database, Cache: noRedis, Clock: clock.System{}, Catalog: simCatalog{fakeCatalog{routes: testRoutes}},
		Privacy: simPrivacy{}, Apps: simApps{id: app}, Traffic: simTraffic{shapes: shapes},
	}).svc

	t.Run("no draft yet", func(t *testing.T) {
		set, err := svc.getSet(ctx)
		if err != nil || set.Draft != nil || set.Active != nil || set.ManagedByFile {
			t.Fatalf("set = %+v, err %v", set, err)
		}
		if _, err := svc.impact(ctx); !errors.Is(err, errNoDraft) {
			t.Errorf("impact err = %v", err)
		}
	})

	t.Run("save and validate", func(t *testing.T) {
		var invalid invalidError
		if _, err := svc.saveDraft(ctx, draftBody{SourceYAML: "policies: [{name: Bad Name}]"}); !errors.As(err, &invalid) {
			t.Errorf("invalid policy saved: %v", err)
		}
		view, err := svc.validateText(ctx, draftBody{SourceYAML: "policies:\n  - name: x\n    when:\n      detection: [NOPE]\n    then:\n      action: allow\n"})
		if err != nil || view.Valid || len(view.Errors) != 1 || view.Errors[0].Line != nil {
			t.Errorf("validation = %+v, err %v", view, err)
		}
		first, err := svc.saveDraft(ctx, draftBody{SourceYAML: maskEmail, Note: "first"})
		if err != nil || first.Status != "draft" || first.Version != 1 {
			t.Fatalf("draft = %+v, err %v", first, err)
		}
		second, err := svc.saveDraft(ctx, draftBody{SourceYAML: blockEmail})
		if err != nil || second.Version != 1 || second.SourceYAML != blockEmail {
			t.Fatalf("draft = %+v, err %v", second, err)
		}
		set, err := svc.getSet(ctx)
		if err != nil || set.Draft == nil || set.Draft.SourceYAML != blockEmail {
			t.Errorf("set = %+v, err %v", set, err)
		}
	})

	t.Run("simulate uses the draft", func(t *testing.T) {
		got, err := svc.simulate(ctx, simulateBody{ApplicationID: app, Text: "mail a@b.co now"})
		if err != nil {
			t.Fatal(err)
		}
		if got.Decision != outcomeBlocked || got.TransformedText != nil || got.DataClass != "confidential" ||
			!reflect.DeepEqual(got.MatchedRules, []string{"block_email"}) ||
			!reflect.DeepEqual(got.Detections, []countView{{Type: "EMAIL", Count: 1}}) {
			t.Errorf("result = %+v", got)
		}
		if _, err := svc.saveDraft(ctx, draftBody{SourceYAML: maskEmail}); err != nil {
			t.Fatal(err)
		}
		got, err = svc.simulate(ctx, simulateBody{ApplicationID: app, Text: "mail a@b.co now"})
		if err != nil || got.Decision != outcomeMasked || got.TransformedText == nil || *got.TransformedText != "mail [EMAIL] now" ||
			got.TargetModel == nil || *got.TargetModel != "Claude Sonnet" {
			t.Errorf("result = %+v, err %v", got, err)
		}
		plain, err := svc.simulate(ctx, simulateBody{ApplicationID: app, Text: "hello"})
		if err != nil || plain.Decision != outcomeAllowed || plain.Detections == nil || len(plain.Detections) != 0 {
			t.Errorf("plain = %+v, err %v", plain, err)
		}
		if _, err := svc.simulate(ctx, simulateBody{ApplicationID: uuid.New(), Text: "x"}); !errors.Is(err, errNoApplication) {
			t.Errorf("unknown app: %v", err)
		}
		var invalid invalidError
		if _, err := svc.simulate(ctx, simulateBody{ApplicationID: app}); !errors.As(err, &invalid) {
			t.Errorf("empty text: %v", err)
		}
	})

	t.Run("impact against active", func(t *testing.T) {
		if _, err := svc.saveDraft(ctx, draftBody{SourceYAML: blockEmail}); err != nil {
			t.Fatal(err)
		}
		got, err := svc.impact(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// With no active policy, balanced mode tokenizes confidential data.
		want := impactView{Evaluated: 8, Changed: 5, Changes: []changeView{{From: outcomeMasked, To: outcomeBlocked, Count: 5}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("impact = %+v, want %+v", got, want)
		}
	})

	t.Run("a set from a file cannot be edited", func(t *testing.T) {
		if err := svc.SyncFiles(ctx, [][]byte{[]byte(maskEmail)}); err != nil {
			t.Fatal(err)
		}
		set, err := svc.getSet(ctx)
		if err != nil || !set.ManagedByFile || set.Active == nil {
			t.Fatalf("set = %+v, err %v", set, err)
		}
		if _, err := svc.saveDraft(ctx, draftBody{SourceYAML: blockEmail}); !errors.Is(err, errManagedByFile) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestOutcomeOf(t *testing.T) {
	for _, tc := range []struct {
		action, class   string
		detected, local bool
		want            string
	}{
		{ActionAllow, "public", false, false, outcomeAllowed},
		{ActionAllow, "restricted", true, true, outcomeKeptLocal},
		{ActionAllow, "confidential", true, true, outcomeAllowed},
		{ActionLoggedOnly, "confidential", true, false, outcomeLogged},
		{ActionTokenize, "confidential", true, false, outcomeMasked},
		{ActionMask, "restricted", false, false, outcomeAllowed},
		{ActionRoute, "restricted", true, true, outcomeKeptLocal},
		{ActionRoute, "restricted", true, false, outcomeAllowed},
		{ActionBlock, "restricted", true, false, outcomeBlocked},
	} {
		if got := outcomeOf(tc.action, tc.class, tc.detected, tc.local); got != tc.want {
			t.Errorf("%+v = %s", tc, got)
		}
	}
}
