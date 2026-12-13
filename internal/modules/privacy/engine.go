package privacy

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/weirhq/weir/internal/modules/privacy/detectors"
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
	scanned := make([]string, len(texts))
	offsets := make([][]int32, len(texts))
	for t, text := range texts {
		scanned[t], offsets[t] = normalize(text)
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
		for t, spans := range found.spans {
			out.Texts[t] = append(out.Texts[t], original(spans, offsets[t], len(scanned[t]))...)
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
// the longest. A dropped span of another type that lies within a kept one,
// including one of the same extent, is returned as nested, so that its data
// class and policies still count. A dropped
// free text span, such as a name that runs into a phone number, keeps the parts
// nothing else covers. Spans outside the text are dropped. Both results are in
// text order.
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
		if i := slices.IndexFunc(owner[s.Start:s.End], func(o int32) bool { return o != 0 }); i >= 0 {
			k := kept[owner[s.Start+i]-1]
			if k.Start <= s.Start && s.End <= k.End && s.Type != k.Type {
				nested = append(nested, s)
			} else if detectors.FreeText(s.Type) {
				for _, piece := range uncovered(s, owner, text) {
					keep(piece)
				}
			}
			continue
		}
		keep(s)
	}
	byStart := func(a, b Span) int { return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.Type, b.Type)) }
	slices.SortFunc(kept, byStart)
	slices.SortFunc(nested, byStart)
	return kept, nested
}

// uncovered returns the parts of s that no kept span covers and that still hold
// a word.
func uncovered(s Span, owner []int32, text string) []Span {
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
		from, to := start, end
		start = end
		for from < to && !wordStart(text[from:to]) {
			_, size := utf8.DecodeRuneInString(text[from:to])
			from += size
		}
		for to > from {
			r, size := utf8.DecodeLastRuneInString(text[from:to])
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				break
			}
			to -= size
		}
		if utf8.RuneCountInString(text[from:to]) >= 2 && strings.ContainsFunc(text[from:to], unicode.IsLetter) {
			out = append(out, Span{Type: s.Type, Start: from, End: to, Score: s.Score})
		}
	}
	return out
}

func wordStart(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
