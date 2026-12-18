package privacy

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egiwibowo13/weir/internal/modules/privacy/detectors"
)

// defaultTimeout bounds one detector over all texts of a request, and is added
// again for every MiB of them. It is generous, as a detector that runs out of
// time misses its data.
const defaultTimeout = 2 * time.Second

type engine struct {
	detectors []Detector
	timeout   time.Duration
}

// NewEngine runs the given detectors, each with a time limit that grows with
// the size of the texts.
func NewEngine(detectors []Detector, timeout time.Duration) Engine {
	return &engine{detectors: detectors, timeout: timeout}
}

type detection struct {
	spans [][]Span // by text
	err   error
}

// batcher is a detector that handles all texts of a request at once and needs
// its own time budget, as one that calls another service does.
type batcher interface {
	DetectAll(ctx context.Context, texts []string) ([][]Span, error)
	Budget(texts []string) time.Duration
}

// Scan implements Engine.
func (e *engine) Scan(ctx context.Context, texts []string) (ScanResult, error) {
	var scanned []string
	var read []view
	var source []int // for each scanned view, the text it came from
	for t, text := range texts {
		for _, v := range views(text) {
			scanned, read, source = append(scanned, v.text), append(read, v), append(source, t)
		}
	}
	limit := e.limit(scanned)
	limited := make([]context.Context, len(e.detectors))
	results := make([]chan detection, len(e.detectors))
	for i, d := range e.detectors {
		budget := limit
		if batch, ok := d.(batcher); ok {
			budget = max(budget, batch.Budget(scanned))
		}
		var cancel context.CancelFunc
		limited[i], cancel = context.WithTimeout(ctx, budget)
		defer cancel()
		results[i] = make(chan detection, 1) // buffered, a late detector never blocks
		go func() { results[i] <- run(limited[i], d, scanned) }()
	}

	out := ScanResult{Texts: make([][]Span, len(texts)), Nested: make([][]Span, len(texts))}
	for i, d := range e.detectors {
		var found detection
		select {
		case found = <-results[i]:
		case <-limited[i].Done():
			select {
			case found = <-results[i]: // finished just in time
			default:
				found.err = limited[i].Err()
			}
		}
		if found.err != nil {
			out.Failed = append(out.Failed, d.ID())
		}
		// A detector may return what it found before it failed.
		for i, spans := range found.spans {
			t := source[i]
			out.Texts[t] = append(out.Texts[t], read[i].original(spans)...)
		}
	}
	if err := ctx.Err(); err != nil {
		return ScanResult{}, err
	}
	for t := range out.Texts {
		out.Texts[t], out.Nested[t] = merge(out.Texts[t], texts[t])
	}
	return out, nil
}

// limit keeps a large request from going unchecked only because it is large.
func (e *engine) limit(texts []string) time.Duration {
	size := 0
	for _, text := range texts {
		size += len(text)
	}
	return e.timeout * time.Duration(1+size>>20)
}

// run applies one detector to every text. A panic counts as a failure of that
// detector only, and its value is dropped as it could quote the text.
func run(ctx context.Context, d Detector, texts []string) (out detection) {
	defer func() {
		if recover() != nil {
			out = detection{err: errDetectorPanic}
		}
	}()
	if batch, ok := d.(batcher); ok {
		out.spans, out.err = batch.DetectAll(ctx, texts) // partial on error
		return out
	}
	out.spans = make([][]Span, len(texts))
	for i, text := range texts {
		spans, err := d.Detect(ctx, text)
		if err != nil {
			return detection{err: err}
		}
		out.spans[i] = spans
	}
	return out
}

// merge keeps, of spans that overlap, the one with the highest score and then
// the longest. A dropped span keeps the parts nothing else covers, so no
// detected byte is left in the open. A dropped span of another type is also
// returned as nested, so that its data class and policies still count. Spans
// outside the text are dropped. Both results are in text order.
func merge(spans []Span, text string) (kept, nested []Span) {
	length := len(text)
	spans = slices.DeleteFunc(spans, func(s Span) bool { return s.Start < 0 || s.End > length || s.Start >= s.End })
	slices.SortFunc(spans, func(a, b Span) int {
		return cmp.Or(
			cmp.Compare(b.Score, a.Score),
			cmp.Compare(b.End-b.Start, a.End-a.Start),
			cmp.Compare(a.Start, b.Start),
			cmp.Compare(a.Type, b.Type),
		)
	})
	// Kept spans are disjoint and so are those of one detector, so this stays
	// linear in the text length however many spans there are.
	owner := make([]int32, length) // 1 + index into kept
	keep := func(s Span) {
		kept = append(kept, s)
		for i := s.Start; i < s.End; i++ {
			owner[i] = int32(len(kept))
		}
	}
	for _, s := range spans {
		i := slices.IndexFunc(owner[s.Start:s.End], func(o int32) bool { return o != 0 })
		if i < 0 {
			keep(s)
			continue
		}
		winner := kept[owner[s.Start+i]-1]
		within := winner.Start <= s.Start && s.End <= winner.End
		if !within {
			for _, piece := range uncovered(s, owner, text) {
				keep(piece)
			}
		}
		// A name, organization or place inside another value is part of it,
		// such as the name in an email or a street named after a person. A
		// person written after an address is not.
		partOf := within && detectors.FreeText(s.Type) &&
			(winner.Type != "ADDRESS" || !detectors.NameAfterAddress(text[winner.Start:s.Start], text[s.Start:s.End]))
		if s.Type != winner.Type && !partOf {
			nested = append(nested, s)
		}
	}
	byStart := func(a, b Span) int { return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.Type, b.Type)) }
	slices.SortFunc(kept, byStart)
	slices.SortFunc(nested, byStart)
	return kept, slices.Compact(nested)
}

// uncovered returns the parts of s that no kept span covers and that hold a
// letter or a digit. Free text is also trimmed to its words.
func uncovered(s Span, owner []int32, text string) []Span {
	alnum := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	trim := unicode.IsSpace
	if detectors.FreeText(s.Type) {
		trim = func(r rune) bool { return !alnum(r) }
	}
	var out []Span
	for start := s.Start; start < s.End; {
		if owner[start] != 0 {
			start++
			continue
		}
		end := start
		for end < s.End && owner[end] == 0 {
			end++
		}
		from := end - len(strings.TrimLeftFunc(text[start:end], trim))
		to := from + len(strings.TrimRightFunc(text[from:end], trim))
		start = end
		piece := text[from:to]
		if !strings.ContainsFunc(piece, alnum) {
			continue
		}
		if detectors.FreeText(s.Type) && (utf8.RuneCountInString(piece) < 2 || !strings.ContainsFunc(piece, unicode.IsLetter)) {
			continue
		}
		out = append(out, Span{Type: s.Type, Start: from, End: to, Score: s.Score})
	}
	return out
}
