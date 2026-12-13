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
		"apart and in order": {[]Span{s("B", 5, 8, .5), s("A", 0, 3, .5)}, []string{"A", "B"}},
		"touching stay":      {[]Span{s("A", 0, 3, .5), s("B", 3, 6, .5)}, []string{"A", "B"}},
		"higher score wins":  {[]Span{s("LONG", 0, 9, .5), s("SURE", 2, 4, .9)}, []string{"LONG", "SURE", "LONG"}},
		"same score, longer": {[]Span{s("SHORT", 0, 4, .9), s("LONG", 2, 9, .9)}, []string{"SHORT", "LONG"}},
		"within, gone":       {[]Span{s("IN", 3, 5, .5), s("OUT", 2, 9, .9)}, []string{"OUT"}},
		"rest of a loser":    {[]Span{s("MID", 2, 6, .8), s("TOP", 5, 9, .9), s("LEFT", 0, 3, .5)}, []string{"LEFT", "MID", "TOP"}},
		"invalid dropped":    {[]Span{s("A", -1, 3, 1), s("B", 4, 4, 1), s("C", 2, 99, 1), s("D", 0, 1, .1)}, []string{"D"}},
	} {
		var got []string
		kept, _ := merge(tt.in, "abcdefghij")
		for _, span := range kept {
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

func TestScanLimitGrowsWithSize(t *testing.T) {
	e := &engine{timeout: time.Second}
	mib := strings.Repeat("a", 1<<20)
	for _, tt := range []struct {
		texts []string
		want  time.Duration
	}{{nil, time.Second}, {[]string{"a"}, time.Second}, {[]string{mib}, 2 * time.Second}, {[]string{mib, mib, "a"}, 3 * time.Second}} {
		if got := e.limit(tt.texts); got != tt.want {
			t.Errorf("%d texts: %v", len(tt.texts), got)
		}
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

// The words around a number decide between detectors that match the same shape.
func TestScanIndonesiaOverlaps(t *testing.T) {
	for text, want := range map[string]string{
		"NIK 3171231505900001":              "ID_NIK",
		"KK 3171231505900001":               "ID_KK",
		"NPWP 3171231505900001":             "ID_NPWP",
		"kartu 4111 1111 1111 1111":         "CREDIT_CARD", // also shaped like a NIK
		"BPJS 0812345678901":                "ID_BPJS",     // also shaped like a phone
		"rekening BCA 1234567890":           "ID_BANK_ACCOUNT",
		"rekening BCA, telp 081234567890":   "PHONE",
		"bank: NIK 3171231505900001":        "ID_NIK",
		"plat B 1234 XYZ":                   "ID_PLATE",
		"NIK 3171231505900001 (bukan 4111)": "ID_NIK",
	} {
		got, err := New(Deps{}).Service().Scan(context.Background(), []string{text})
		if err != nil {
			t.Fatal(err)
		}
		var types []string
		for _, s := range got.Texts[0] {
			types = append(types, s.Type)
		}
		if !slices.Equal(types, []string{want}) {
			t.Errorf("%q: %v, want %s", text, types, want)
		}
	}
}

// A secret or card inside a URL is covered by the URL, and still reported.
func TestScanNested(t *testing.T) {
	text := "buka https://x.id/a?token=1&api_key=" + "sk-" + "proj-4fQz8Lm2Xc7Vb1Nk9Rt5Wy3H&cc=4111111111111111"
	got, err := New(Deps{}).Service().Scan(context.Background(), []string{text})
	if err != nil {
		t.Fatal(err)
	}
	types := func(spans []Span) (out []string) {
		for _, s := range spans {
			out = append(out, s.Type)
		}
		return out
	}
	if !slices.Equal(types(got.Texts[0]), []string{"URL_WITH_TOKEN"}) {
		t.Errorf("kept %v", types(got.Texts[0]))
	}
	if n := types(got.Nested[0]); !slices.Contains(n, "SECRET_API_KEY") || !slices.Contains(n, "CREDIT_CARD") {
		t.Errorf("nested %v", n)
	}
}

func TestScanSecretOverlaps(t *testing.T) {
	for text, want := range map[string]string{
		"postgres://weir:s3cret@db.contoh.id/x":    "DB_CONNECTION", // also reads as an email
		"password: budi1234@contoh.co.id":          "SECRET_API_KEY",
		"pasien diabetes":                          "HEALTH_TERMS",
		"token=eyJhbGciOiJIUzI1NiJ9.eyJhIjoxfQ.x9": "JWT",
	} {
		got, err := New(Deps{}).Service().Scan(context.Background(), []string{text})
		if err != nil || len(got.Texts[0]) != 1 || got.Texts[0][0].Type != want {
			t.Errorf("%q: %+v %v", text, got.Texts, err)
		}
	}
}

// A name from the NER service that runs into a pattern keeps the rest of it.
func TestScanFreeTextKeepsUncoveredParts(t *testing.T) {
	text := "Budi Santoso, 081234567890 (Jakarta)"
	whole := Span{Type: "PERSON", Start: 0, End: len(text), Score: 0.4}
	phone := Span{Type: "PHONE", Start: 14, End: 26, Score: 0.75}
	got, err := NewEngine([]Detector{returns("NER", whole), returns("PHONE", phone)}, time.Second).
		Scan(context.Background(), []string{text})
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	for _, s := range got.Texts[0] {
		values = append(values, s.Type+":"+text[s.Start:s.End])
	}
	want := []string{"PERSON:Budi Santoso", "PHONE:081234567890", "PERSON:Jakarta"}
	if !slices.Equal(values, want) {
		t.Errorf("%q", values)
	}
	// Nothing is left of a name that another span covers but for punctuation.
	kept, _ := merge([]Span{{Type: "PHONE", Start: 1, End: 4, Score: 1}, {Type: "ORG", Start: 0, End: 5, Score: .4}}, "(123)")
	if len(kept) != 1 {
		t.Errorf("%+v", kept)
	}
}

type slowBatch struct {
	fake
	takes, budget time.Duration
}

func (s slowBatch) Budget([]string) time.Duration { return s.budget }

func (s slowBatch) DetectAll(ctx context.Context, texts []string) ([][]Span, error) {
	select {
	case <-time.After(s.takes):
		return make([][]Span, len(texts)), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// A detector that calls a service gets the time it asks for, without giving the
// others more.
func TestScanBatchBudget(t *testing.T) {
	enough := slowBatch{fake: fake{id: "ENOUGH"}, takes: 80 * time.Millisecond, budget: time.Second}
	short := slowBatch{fake: fake{id: "SHORT"}, takes: time.Second, budget: 0}
	stuck := fake{"STUCK", func(ctx context.Context, _ string) ([]Span, error) { <-ctx.Done(); return nil, ctx.Err() }}
	got, err := NewEngine([]Detector{enough, short, stuck}, 30*time.Millisecond).Scan(context.Background(), []string{"a"})
	if err != nil || !slices.Equal(got.Failed, []string{"SHORT", "STUCK"}) {
		t.Errorf("%v %v", got.Failed, err)
	}
}

type partial struct{ slowBatch }

func (partial) DetectAll(context.Context, []string) ([][]Span, error) {
	return [][]Span{{{Type: "PERSON", Start: 0, End: 4, Score: 0.4}}}, errDetectorPanic
}

// What a detector found before it failed is kept.
func TestScanKeepsPartialResults(t *testing.T) {
	got, err := NewEngine([]Detector{partial{slowBatch{fake: fake{id: "NER"}}}}, time.Second).
		Scan(context.Background(), []string{"Budi"})
	if err != nil || !slices.Equal(got.Failed, []string{"NER"}) || len(got.Texts[0]) != 1 {
		t.Errorf("%+v %v", got, err)
	}
}
