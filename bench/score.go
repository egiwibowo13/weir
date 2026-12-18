package main

import (
	"context"
	"errors"
	"slices"

	"golang.org/x/sync/errgroup"

	"github.com/egiwibowo13/weir/pkg/privacy"
)

// score counts the results of one type.
type score struct {
	values    int // made up values of this type
	found     int // fully covered by a detection of this type
	partly    int // of the rest, partly covered by one
	hidden    int // fully covered by detections of any type, so tokenized
	reported  int // detections of this type
	confirmed int // of those, over a value of this type
	stray     int // of the rest, over no value at all
}

type results struct {
	types     map[string]*score
	negatives int
	alarms    map[string]int // negatives with a detection, by type
	alarmed   int            // negatives with any detection
}

func (r *results) of(name string) *score {
	if r.types[name] == nil {
		r.types[name] = &score{}
	}
	return r.types[name]
}

// covers reports whether the spans together hold every byte of want.
func covers(spans []privacy.Span, want privacy.Span) bool {
	held := make([]bool, want.End-want.Start)
	for _, s := range spans {
		for i := max(s.Start, want.Start); i < min(s.End, want.End); i++ {
			held[i-want.Start] = true
		}
	}
	return !slices.Contains(held, false)
}

func overlaps(a, b privacy.Span) bool { return a.Start < b.End && b.Start < a.End }

// evaluate scans every sample and counts. A sample without truth is a negative.
func evaluate(ctx context.Context, engine *privacy.Engine, samples []sample) (results, error) {
	out := results{types: map[string]*score{}, alarms: map[string]int{}}
	// The scans run side by side, as each waits on the NER service. The counting
	// below stays in order.
	scans := make([]privacy.ScanResult, len(samples))
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(8)
	for i, s := range samples {
		group.Go(func() error {
			scanned, err := engine.Scan(ctx, []string{s.text})
			if err != nil {
				return err
			}
			if len(scanned.Failed) > 0 {
				return errors.New("bench: a detector failed, so the numbers would be wrong")
			}
			scans[i] = scanned
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return out, err
	}
	for i, s := range samples {
		scanned := scans[i]
		// Nested detections count for classification and policy too.
		detections := slices.Concat(scanned.Texts[0], scanned.Nested[0])
		for _, d := range detections {
			row := out.of(d.Type)
			row.reported++
			switch {
			case slices.ContainsFunc(s.truth, func(t privacy.Span) bool { return t.Type == d.Type && overlaps(t, d) }):
				row.confirmed++
			case !slices.ContainsFunc(s.truth, func(t privacy.Span) bool { return overlaps(t, d) }):
				row.stray++
			}
		}
		for _, want := range s.truth {
			row := out.of(want.Type)
			row.values++
			same := slices.DeleteFunc(slices.Clone(detections), func(d privacy.Span) bool { return d.Type != want.Type })
			switch {
			case covers(same, want):
				row.found++
			case slices.ContainsFunc(same, func(d privacy.Span) bool { return overlaps(d, want) }):
				row.partly++
			}
			if covers(scanned.Texts[0], want) {
				row.hidden++
			}
		}
		if len(s.truth) == 0 {
			out.negatives++
			seen := map[string]bool{}
			for _, d := range detections {
				if !seen[d.Type] {
					seen[d.Type] = true
					out.alarms[d.Type]++
				}
			}
			if len(detections) > 0 {
				out.alarmed++
			}
		}
	}
	return out, nil
}
