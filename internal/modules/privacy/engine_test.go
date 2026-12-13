package privacy

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

type fake struct {
	id     string
	detect func(ctx context.Context, text string) ([]Span, error)
}

func (f fake) ID() string   { return f.id }
func (f fake) Pack() string { return "test" }
func (f fake) Detect(ctx context.Context, text string) ([]Span, error) {
	return f.detect(ctx, text)
}

func returns(id string, spans ...Span) fake {
	return fake{id, func(context.Context, string) ([]Span, error) { return slices.Clone(spans), nil }}
}

func TestMerge(t *testing.T) {
	s := func(name string, start, end int, score float64) Span {
		return Span{Type: name, Start: start, End: end, Score: score}
	}
	for name, tt := range map[string]struct {
		in   []Span
		want []string
	}{
		"apart and in order":    {[]Span{s("B", 5, 8, .5), s("A", 0, 3, .5)}, []string{"A", "B"}},
		"touching stay":         {[]Span{s("A", 0, 3, .5), s("B", 3, 6, .5)}, []string{"A", "B"}},
		"higher score wins":     {[]Span{s("LONG", 0, 9, .5), s("SURE", 2, 4, .9)}, []string{"SURE"}},
		"same score, longer":    {[]Span{s("SHORT", 0, 4, .9), s("LONG", 2, 9, .9)}, []string{"LONG"}},
		"loser frees neighbour": {[]Span{s("MID", 2, 6, .8), s("TOP", 5, 9, .9), s("LEFT", 0, 3, .5)}, []string{"LEFT", "TOP"}},
		"invalid dropped":       {[]Span{s("A", -1, 3, 1), s("B", 4, 4, 1), s("C", 2, 99, 1), s("D", 0, 1, .1)}, []string{"D"}},
	} {
		var got []string
		for _, span := range merge(tt.in, 10) {
			got = append(got, span.Type)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestScanBuiltins(t *testing.T) {
	texts := []string{
		"email budi@contoh.co.id",
		"buka https://x.id/a?token=1&email=budi@contoh.co.id&ip=10.0.0.1",
		"IBAN GB82 WEST 1234 5698 7654 32 dan kartu 4111 1111 1111 1111",
		"tidak ada apa apa",
	}
	got, err := New(Deps{}).Service().Scan(context.Background(), texts)
	if err != nil || len(got.Failed) != 0 || len(got.Texts) != len(texts) {
		t.Fatal(got, err)
	}
	want := [][]string{{"EMAIL"}, {"URL_WITH_TOKEN"}, {"IBAN", "CREDIT_CARD"}, nil}
	for i, spans := range got.Texts {
		var types []string
		for _, s := range spans {
			types = append(types, s.Type)
		}
		if !slices.Equal(types, want[i]) {
			t.Errorf("text %d: %v", i, types)
		}
	}
}

func TestScanFailures(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	good := returns("GOOD", Span{Type: "GOOD", Start: 0, End: 1, Score: 1})
	engine := NewEngine([]Detector{
		good,
		fake{"STUCK", func(context.Context, string) ([]Span, error) { <-release; return nil, nil }},
		fake{"BROKEN", func(context.Context, string) ([]Span, error) { return nil, errors.New("no") }},
		fake{"PANICS", func(context.Context, string) ([]Span, error) { panic("boom") }},
	}, 50*time.Millisecond)

	got, err := engine.Scan(context.Background(), []string{"ab"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Failed, []string{"STUCK", "BROKEN", "PANICS"}) || len(got.Texts[0]) != 1 {
		t.Errorf("%+v", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := engine.Scan(ctx, []string{"ab"}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestScanRunsInParallel(t *testing.T) {
	const n = 4
	started := make(chan struct{}, n)
	all := make(chan struct{})
	var detectors []Detector
	for range n {
		detectors = append(detectors, fake{"D", func(ctx context.Context, _ string) ([]Span, error) {
			started <- struct{}{}
			select {
			case <-all:
				return nil, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}})
	}
	go func() {
		for range n {
			<-started
		}
		close(all) // only reached when all run at once
	}()
	got, err := NewEngine(detectors, 2*time.Second).Scan(context.Background(), []string{"x"})
	if err != nil || len(got.Failed) != 0 {
		t.Error(got, err)
	}
}

// Many matches must not make a scan quadratic, or a large request would run out
// of time and go unchecked.
func TestScanManyMatches(t *testing.T) {
	text := strings.Repeat("2001:db8::1 10.0.0.1 081234567890, a@b.co ", 6000)
	got, err := New(Deps{}).Service().Scan(context.Background(), []string{text})
	if err != nil || len(got.Failed) != 0 || len(got.Texts[0]) != 4*6000 {
		t.Fatalf("%d spans, failed %v, %v", len(got.Texts[0]), got.Failed, err)
	}
}
