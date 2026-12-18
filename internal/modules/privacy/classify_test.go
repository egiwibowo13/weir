package privacy

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/privacy/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

type memStore struct {
	overrides []dbgen.DetectorOverride
	custom    []dbgen.CustomDetector
	err       error
	reads     int
}

func (m *memStore) ListDetectorOverrides(context.Context) ([]dbgen.DetectorOverride, error) {
	m.reads++
	return m.overrides, m.err
}

func (m *memStore) ListCustomDetectors(context.Context) ([]dbgen.CustomDetector, error) {
	return m.custom, m.err
}

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

func detected(types ...string) ScanResult {
	var spans []Span
	for _, t := range types {
		spans = append(spans, Span{Type: t})
	}
	return ScanResult{Texts: [][]Span{spans}}
}

func classOf(t *testing.T, c *classifier, result ScanResult, floor DataClass) DataClass {
	t.Helper()
	got, err := c.Classify(context.Background(), result, floor)
	if err != nil {
		t.Fatal(err)
	}
	return got.Class
}

// TestDefaultClasses holds the table of plan 8.1.
func TestDefaultClasses(t *testing.T) {
	c := &classifier{store: &memStore{}, clock: clock.System{}}
	for class, types := range map[DataClass][]string{
		ClassInternal: {"IP_ADDRESS", "ID_PLATE", "ORG"},
		ClassConfidential: {"EMAIL", "PHONE", "IBAN", "URL_WITH_TOKEN", "ID_NIK", "ID_NPWP", "ID_KK", "ID_BPJS",
			"ID_BANK_ACCOUNT", "SECRET_API_KEY", "PRIVATE_KEY", "JWT", "DB_CONNECTION", "PERSON", "ADDRESS"},
		ClassRestricted: {"CREDIT_CARD", "HEALTH_TERMS"},
	} {
		for _, name := range types {
			if got := classOf(t, c, detected(name), ClassPublic); got != class {
				t.Errorf("%s is %s, want %s", name, got, class)
			}
		}
	}
}

func TestEveryBuiltinDetectorHasAClass(t *testing.T) {
	for _, d := range builtin() {
		if _, ok := builtinClasses[d.ID()]; !ok {
			t.Errorf("%s has no class", d.ID())
		}
	}
}

func TestClassify(t *testing.T) {
	c := &classifier{store: &memStore{}, clock: clock.System{}}
	for name, tt := range map[string]struct {
		result ScanResult
		floor  DataClass
		want   DataClass
	}{
		"nothing":                  {ScanResult{}, ClassPublic, ClassPublic},
		"no floor":                 {ScanResult{}, "", ClassPublic},
		"highest wins":             {detected("ORG", "EMAIL", "HEALTH_TERMS"), ClassPublic, ClassRestricted},
		"floor raises":             {detected("EMAIL"), ClassRestricted, ClassRestricted},
		"floor never lowers":       {detected("EMAIL"), ClassInternal, ClassConfidential},
		"floor alone":              {ScanResult{}, ClassInternal, ClassInternal},
		"unknown type":             {detected("CUSTOM_GONE"), ClassPublic, ClassConfidential},
		"nested counts":            {ScanResult{Nested: [][]Span{{{Type: "CREDIT_CARD"}}}}, ClassPublic, ClassRestricted},
		"name, nik, email":         {detected("PERSON", "ID_NIK", "EMAIL"), ClassPublic, ClassRestricted},
		"name, nik, phone":         {detected("PERSON", "ID_NIK", "PHONE"), ClassPublic, ClassRestricted},
		"name, address, email":     {detected("PERSON", "ADDRESS", "EMAIL"), ClassPublic, ClassRestricted},
		"name, address, phone":     {detected("PERSON", "ADDRESS", "PHONE"), ClassPublic, ClassRestricted},
		"no name":                  {detected("ID_NIK", "ADDRESS", "EMAIL"), ClassPublic, ClassConfidential},
		"no number and no address": {detected("PERSON", "EMAIL", "PHONE"), ClassPublic, ClassConfidential},
		"no contact":               {detected("PERSON", "ID_NIK", "ADDRESS"), ClassPublic, ClassConfidential},
		"across messages": {ScanResult{
			Texts:  [][]Span{{{Type: "PERSON"}}, {{Type: "ADDRESS"}}},
			Nested: [][]Span{nil, {{Type: "PHONE"}}},
		}, ClassPublic, ClassRestricted},
	} {
		if got := classOf(t, c, tt.result, tt.floor); got != tt.want {
			t.Errorf("%s: %s, want %s", name, got, tt.want)
		}
	}
	got, err := c.Classify(context.Background(), detected("PHONE", "EMAIL", "PHONE"), ClassPublic)
	if err != nil || !slices.Equal(got.Types, []string{"EMAIL", "PHONE"}) {
		t.Errorf("types %v, %v", got.Types, err)
	}
}

func TestClassesSetByAdmin(t *testing.T) {
	public, restricted := dbgen.DataClassPublic, dbgen.DataClassRestricted
	store := &memStore{
		overrides: []dbgen.DetectorOverride{
			{DetectorID: "EMAIL", DataClass: &public},
			{DetectorID: "ID_NIK", DataClass: &restricted},
			{DetectorID: "PHONE"}, // only switched on or off
			{DetectorID: "PERSON", DataClass: &public},
		},
		custom: []dbgen.CustomDetector{{DetectorID: "CUSTOM_MEMBER", DataClass: dbgen.DataClassInternal}},
	}
	c := &classifier{store: store, clock: clock.System{}}
	for name, want := range map[string]DataClass{
		"EMAIL": ClassPublic, "ID_NIK": ClassRestricted, "PHONE": ClassConfidential, "CUSTOM_MEMBER": ClassInternal,
	} {
		if got := classOf(t, c, detected(name), ClassPublic); got != want {
			t.Errorf("%s is %s, want %s", name, got, want)
		}
	}
	// Lowering single types does not switch the combination rule off.
	if got := classOf(t, c, detected("PERSON", "ADDRESS", "EMAIL"), ClassPublic); got != ClassRestricted {
		t.Errorf("combination is %s", got)
	}
}

func TestClassCache(t *testing.T) {
	restricted := dbgen.DataClassRestricted
	broken := errors.New("down")
	store := &memStore{err: broken}
	now := &testClock{time.Unix(0, 0)}
	c := &classifier{store: store, clock: now}
	if _, err := c.Classify(context.Background(), detected("EMAIL"), ClassPublic); !errors.Is(err, broken) {
		t.Fatalf("classified without the admin classes: %v", err)
	}

	store.err = nil
	store.overrides = []dbgen.DetectorOverride{{DetectorID: "EMAIL", DataClass: &restricted}}
	for range 3 {
		classOf(t, c, detected("EMAIL"), ClassPublic)
	}
	if store.reads != 2 {
		t.Errorf("%d reads", store.reads)
	}

	store.err = broken
	now.now = now.now.Add(classTTL)
	for range 3 {
		if got := classOf(t, c, detected("EMAIL"), ClassPublic); got != ClassRestricted {
			t.Errorf("stale class is %s", got)
		}
	}
	if store.reads != 3 {
		t.Errorf("%d reads while down", store.reads)
	}

	store.err, store.overrides = nil, nil
	now.now = now.now.Add(classTTL)
	if got := classOf(t, c, detected("EMAIL"), ClassPublic); got != ClassConfidential {
		t.Errorf("class after refresh is %s", got)
	}
}

// hangingStore answers only when the read is given up.
type hangingStore struct {
	memStore
	hang    bool
	entered chan struct{}
}

func (h *hangingStore) ListDetectorOverrides(ctx context.Context) ([]dbgen.DetectorOverride, error) {
	if !h.hang {
		return h.memStore.ListDetectorOverrides(ctx)
	}
	h.entered <- struct{}{}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestHangingDatabase(t *testing.T) {
	store := &hangingStore{entered: make(chan struct{}, 1)}
	now := &testClock{time.Unix(0, 0)}
	c := &classifier{store: store, clock: now}
	classOf(t, c, detected("EMAIL"), ClassPublic)

	store.hang = true
	now.now = now.now.Add(classTTL)
	ctx, cancel := context.WithCancel(context.Background())
	refreshed := make(chan error, 1)
	go func() {
		_, err := c.Classify(ctx, detected("EMAIL"), ClassPublic)
		refreshed <- err
	}()
	<-store.entered
	cancel() // the refresh goes on, and others do not wait for it
	if got := classOf(t, c, detected("EMAIL"), ClassPublic); got != ClassConfidential {
		t.Errorf("class during a refresh is %s", got)
	}
	select {
	case err := <-refreshed:
		t.Fatalf("refresh ended with the request: %v", err)
	default:
	}
	if err := <-refreshed; err != nil {
		t.Errorf("refresh that timed out: %v", err)
	}

	first := &classifier{store: store, clock: now}
	if _, err := first.Classify(context.Background(), detected("EMAIL"), ClassPublic); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("first read: %v", err)
	}
}

func TestClassifyWithoutDatabase(t *testing.T) {
	svc := New(Deps{Clock: clock.System{}}).Service()
	got, err := svc.Classify(context.Background(), detected("EMAIL"), ClassPublic)
	if err != nil || got.Class != ClassConfidential {
		t.Errorf("%s, %v", got.Class, err)
	}
}

func TestParseDataClass(t *testing.T) {
	for in, want := range map[string]DataClass{"": ClassPublic, " Restricted ": ClassRestricted, "internal": ClassInternal} {
		if got, err := ParseDataClass(in); err != nil || got != want {
			t.Errorf("%q: %s, %v", in, got, err)
		}
	}
	if _, err := ParseDataClass("secret"); !errors.Is(err, ErrUnknownDataClass) {
		t.Errorf("err = %v", err)
	}
}

// TestClassifyFromDatabase checks the queries behind the admin classes.
func TestClassifyFromDatabase(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	q := dbgen.New(database.Pool)
	restricted := dbgen.DataClassRestricted
	if err := q.UpsertDetectorOverride(ctx, dbgen.UpsertDetectorOverrideParams{DetectorID: "EMAIL", Enabled: true, DataClass: &restricted}); err != nil {
		t.Fatal(err)
	}
	pattern := `M\d{6}`
	if _, err := q.CreateCustomDetector(ctx, dbgen.CreateCustomDetectorParams{
		ID: uuid.New(), DetectorID: "CUSTOM_MEMBER", Name: "Member", Kind: "pattern", Pattern: &pattern,
		DataClass: dbgen.DataClassInternal, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	svc := New(Deps{DB: database, Clock: clock.System{}}).Service()
	for name, want := range map[string]DataClass{"EMAIL": ClassRestricted, "CUSTOM_MEMBER": ClassInternal} {
		got, err := svc.Classify(ctx, detected(name), ClassPublic)
		if err != nil || got.Class != want {
			t.Errorf("%s: %s, %v", name, got.Class, err)
		}
	}
}
