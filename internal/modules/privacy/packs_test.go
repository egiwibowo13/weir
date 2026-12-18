package privacy

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/egiwibowo13/weir/internal/platform/clock"
)

type fakePacks struct {
	packs []string
	err   error
	reads int
}

func (f *fakePacks) DetectorPacks(context.Context) ([]string, error) {
	f.reads++
	return f.packs, f.err
}

// packText holds one value of each pack: an email (global), an identity number
// (indonesia) and a key (secrets).
const packText = "rina@contoh.co.id, NIK 3174015708900001, AKIAIOSFODNN7EXAMPLE"

func scanTypes(t *testing.T, engine Engine) []string {
	t.Helper()
	found, err := engine.Scan(context.Background(), []string{packText})
	if err != nil || len(found.Failed) > 0 {
		t.Fatalf("scan: %v, failed %v", err, found.Failed)
	}
	var types []string
	for _, s := range slices.Concat(found.Texts[0], found.Nested[0]) {
		types = append(types, s.Type)
	}
	slices.Sort(types)
	return slices.Compact(types)
}

func TestDetectorPacks(t *testing.T) {
	const email, nik, key = "EMAIL", "ID_NIK", "SECRET_API_KEY"
	for name, tt := range map[string]struct {
		packs []string
		want  []string
	}{
		"no choice":       {nil, []string{email, nik, key}},
		"every pack":      {[]string{"global", "indonesia", "secrets"}, []string{email, nik, key}},
		"global":          {[]string{"global", "secrets"}, []string{email, key}},
		"indonesia":       {[]string{"indonesia", "secrets"}, []string{nik, key}},
		"without secrets": {[]string{"global"}, []string{email, key}},
		"nothing":         {[]string{}, []string{key}},
	} {
		t.Run(name, func(t *testing.T) {
			module := New(Deps{Clock: clock.System{}})
			module.UsePacks(&fakePacks{packs: tt.packs})
			if got := scanTypes(t, module.Service()); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// Packs never turn off the NER service or a detector of a pack they do not know.
func TestInPacksKeepsOtherDetectors(t *testing.T) {
	all := []Detector{fake{id: "PERSON"}}
	if got := inPacks(all, []string{}); len(got) != 1 {
		t.Errorf("got %d detectors", len(got))
	}
}

func TestDetectorPacksRefresh(t *testing.T) {
	now := &testClock{now: time.Unix(0, 0)}
	source := &fakePacks{err: errors.New("down")}
	module := New(Deps{Clock: now})
	svc := module.Service() // taken before UsePacks, as the wiring does
	module.UsePacks(source)

	all, globalOnly := []string{"EMAIL", "ID_NIK", "SECRET_API_KEY"}, []string{"EMAIL", "SECRET_API_KEY"}
	for _, step := range []struct {
		name  string
		after time.Duration
		packs []string
		err   error
		want  []string
		reads int
	}{
		{"never read runs everything", 0, []string{"global"}, errors.New("down"), all, 1},
		{"read on the next scan", 0, []string{"global"}, nil, globalOnly, 2},
		{"cached", packTTL - time.Second, []string{"indonesia"}, nil, globalOnly, 2},
		{"kept when unreadable", time.Second, []string{"indonesia"}, errors.New("down"), globalOnly, 3},
		{"change applies", packTTL, []string{"indonesia"}, nil, []string{"ID_NIK", "SECRET_API_KEY"}, 4},
	} {
		now.now = now.now.Add(step.after)
		source.packs, source.err = step.packs, step.err
		if got := scanTypes(t, svc); !slices.Equal(got, step.want) || source.reads != step.reads {
			t.Errorf("%s: got %v after %d reads, want %v after %d", step.name, got, source.reads, step.want, step.reads)
		}
	}
}

type fakeNER struct {
	fakePacks
	on bool
}

func (f *fakeNER) NEREnabled(context.Context) (bool, error) { return f.on, nil }

// Reload applies a change of the packs or the NER switch at once, before the
// refresh time passes, and the scans that follow use the new detectors.
func TestReloadAppliesWithoutWaiting(t *testing.T) {
	now := &testClock{now: time.Unix(0, 0)}
	source := &fakeNER{fakePacks: fakePacks{packs: []string{"global", "indonesia", "secrets"}}}
	module := New(Deps{Clock: now})
	module.packs.ner = fake{id: "NER", detect: func(context.Context, string) ([]Span, error) {
		return []Span{{Type: "PERSON", Start: 0, End: 1}}, nil
	}}
	module.UsePacks(source)
	svc := module.Service()

	if got := scanTypes(t, svc); !slices.Equal(got, []string{"EMAIL", "ID_NIK", "SECRET_API_KEY"}) {
		t.Fatalf("before: %v", got)
	}
	source.packs, source.on = []string{"indonesia"}, true
	if got := scanTypes(t, svc); slices.Contains(got, "PERSON") || !slices.Contains(got, "EMAIL") {
		t.Fatalf("cached read changed early: %v", got)
	}
	if err := module.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := scanTypes(t, svc); !slices.Equal(got, []string{"ID_NIK", "PERSON", "SECRET_API_KEY"}) {
		t.Errorf("after reload: %v", got)
	}

	// Secrets stay on when no pack is chosen, and a failed reload keeps the detectors.
	source.packs = []string{}
	source.on = false
	if err := module.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := scanTypes(t, svc); !slices.Equal(got, []string{"SECRET_API_KEY"}) {
		t.Errorf("no packs: %v", got)
	}
	source.err = errors.New("down")
	source.packs = []string{"global"}
	if err := module.Reload(context.Background()); err == nil {
		t.Error("expected the read error")
	}
	if got := scanTypes(t, svc); !slices.Equal(got, []string{"SECRET_API_KEY"}) {
		t.Errorf("after failed reload: %v", got)
	}
}
