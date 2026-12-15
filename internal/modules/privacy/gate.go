package privacy

import (
	"context"
	"time"
)

// gate hides the spans of the types in off from d, a detector that finds more
// than one type.
func gate(d Detector, off map[string]bool) Detector {
	g := gated{Detector: d, off: off}
	if b, ok := d.(batcher); ok {
		return gatedBatch{gated: g, batch: b}
	}
	return g
}

type gated struct {
	Detector
	off map[string]bool
}

func (g gated) keep(spans []Span) []Span {
	out := spans[:0:0]
	for _, s := range spans {
		if !g.off[s.Type] {
			out = append(out, s)
		}
	}
	return out
}

// Detect implements Detector.
func (g gated) Detect(ctx context.Context, text string) ([]Span, error) {
	spans, err := g.Detector.Detect(ctx, text)
	return g.keep(spans), err
}

type gatedBatch struct {
	gated
	batch batcher
}

// DetectAll implements batcher.
func (g gatedBatch) DetectAll(ctx context.Context, texts []string) ([][]Span, error) {
	found, err := g.batch.DetectAll(ctx, texts)
	for i := range found {
		found[i] = g.keep(found[i])
	}
	return found, err
}

// Budget implements batcher.
func (g gatedBatch) Budget(texts []string) time.Duration { return g.batch.Budget(texts) }
