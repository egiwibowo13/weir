package privacy

import (
	"cmp"
	"context"
	"slices"
	"time"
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

// Scan implements Engine.
func (e *engine) Scan(ctx context.Context, texts []string) (ScanResult, error) {
	limited, cancel := context.WithTimeout(ctx, e.limit(texts))
	defer cancel()

	results := make([]chan detection, len(e.detectors))
	for i, d := range e.detectors {
		results[i] = make(chan detection, 1) // buffered, a late detector never blocks
		go func() { results[i] <- run(limited, d, texts) }()
	}

	out := ScanResult{Texts: make([][]Span, len(texts))}
	for i, d := range e.detectors {
		var found detection
		select {
		case found = <-results[i]:
		case <-limited.Done():
			select {
			case found = <-results[i]: // finished just in time
			default:
				found.err = limited.Err()
			}
		}
		if found.err != nil {
			out.Failed = append(out.Failed, d.ID())
			continue
		}
		for t, spans := range found.spans {
			out.Texts[t] = append(out.Texts[t], spans...)
		}
	}
	if err := ctx.Err(); err != nil {
		return ScanResult{}, err
	}
	for t := range out.Texts {
		out.Texts[t] = merge(out.Texts[t], len(texts[t]))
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
// the longest. Spans outside the text are dropped. The result is in text order.
func merge(spans []Span, length int) []Span {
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
	taken := make([]bool, length)
	var kept []Span
	for _, s := range spans {
		if slices.Contains(taken[s.Start:s.End], true) {
			continue
		}
		for i := s.Start; i < s.End; i++ {
			taken[i] = true
		}
		kept = append(kept, s)
	}
	slices.SortFunc(kept, func(a, b Span) int { return cmp.Compare(a.Start, b.Start) })
	return kept
}
