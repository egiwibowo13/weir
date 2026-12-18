package reporting

import (
	"context"
	"fmt"
	"time"

	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/modules/reporting/dbgen"
)

type service struct{ deps Deps }

// window is a range cut into buckets of equal length, ending now.
type window struct {
	bucket  time.Duration
	buckets int
}

var windows = map[string]window{
	"24h": {time.Hour, 24},
	"7d":  {24 * time.Hour, 7},
	"30d": {24 * time.Hour, 30},
}

// Overview implements Service.
func (s service) Overview(ctx context.Context, rangeName string) (Overview, error) {
	w, ok := windows[rangeName]
	if !ok {
		return Overview{}, ErrUnknownRange
	}
	length := w.bucket * time.Duration(w.buckets)
	until := s.deps.Clock.Now().UTC().Truncate(time.Microsecond)
	since := until.Add(-length)

	q := dbgen.New(s.deps.DB.Pool)
	var out Overview
	var err error
	if out.HasRequests, err = q.HasRequestEvents(ctx); err != nil {
		return Overview{}, fmt.Errorf("reporting: has requests: %w", err)
	}

	totals, err := q.OverviewTotals(ctx, dbgen.OverviewTotalsParams{Since: since, PreviousSince: since.Add(-length), Until: until})
	if err != nil {
		return Overview{}, fmt.Errorf("reporting: totals: %w", err)
	}
	out.Requests = Metric{totals.Requests, totals.PreviousRequests}
	out.Protected = Metric{totals.Protected, totals.PreviousProtected}
	out.KeptLocal = Metric{totals.KeptLocal, totals.PreviousKeptLocal}
	out.Blocked = Metric{totals.Blocked, totals.PreviousBlocked}
	if totals.Priced > 0 {
		cost := totals.CostUsd.StringFixed(6)
		out.EstimatedCostUSD = &cost
	}

	if out.Traffic, err = traffic(ctx, q, w, since, until); err != nil {
		return Overview{}, err
	}
	if out.TopDetections, err = s.detections(ctx, q, since, until); err != nil {
		return Overview{}, err
	}
	if out.Recent, err = recent(ctx, q, until); err != nil {
		return Overview{}, err
	}
	if out.Providers, err = providers(ctx, q); err != nil {
		return Overview{}, err
	}

	p95, err := q.OverviewOverhead(ctx, dbgen.OverviewOverheadParams{Since: since, Until: until})
	if err != nil {
		return Overview{}, fmt.Errorf("reporting: overhead: %w", err)
	}
	if p95 >= 0 {
		out.OverheadP95MS = &p95
	}
	return out, nil
}

// traffic returns every bucket of the window, also the empty ones.
func traffic(ctx context.Context, q *dbgen.Queries, w window, since, until time.Time) ([]TrafficBucket, error) {
	rows, err := q.OverviewTraffic(ctx, dbgen.OverviewTrafficParams{
		Since: since, Until: until, BucketSeconds: int32(w.bucket / time.Second),
	})
	if err != nil {
		return nil, fmt.Errorf("reporting: traffic: %w", err)
	}
	out := make([]TrafficBucket, w.buckets)
	for i := range out {
		out[i].Start = since.Add(w.bucket * time.Duration(i))
	}
	for _, r := range rows {
		// A request of this very moment belongs to the last bucket.
		b := &out[min(max(int(r.Bucket), 0), w.buckets-1)]
		b.Allowed += r.Allowed
		b.Masked += r.Masked
		b.KeptLocal += r.KeptLocal
		b.Blocked += r.Blocked
	}
	return out, nil
}

// detections adds to each of the most found types the data class it has now.
func (s service) detections(ctx context.Context, q *dbgen.Queries, since, until time.Time) ([]DetectionTotal, error) {
	rows, err := q.OverviewDetections(ctx, dbgen.OverviewDetectionsParams{Since: since, Until: until})
	if err != nil {
		return nil, fmt.Errorf("reporting: detections: %w", err)
	}
	out := make([]DetectionTotal, 0, len(rows))
	for _, r := range rows {
		found := privacy.ScanResult{Texts: [][]privacy.Span{{{Type: r.Type}}}}
		classified, err := s.deps.Classifier.Classify(ctx, found, privacy.ClassPublic)
		if err != nil {
			return nil, fmt.Errorf("reporting: data class: %w", err)
		}
		out = append(out, DetectionTotal{Type: r.Type, Count: r.Total, DataClass: string(classified.Class)})
	}
	return out, nil
}

func recent(ctx context.Context, q *dbgen.Queries, until time.Time) ([]RecentDecision, error) {
	rows, err := q.OverviewRecent(ctx, until)
	if err != nil {
		return nil, fmt.Errorf("reporting: recent: %w", err)
	}
	out := make([]RecentDecision, 0, len(rows))
	for _, r := range rows {
		d := RecentDecision{
			EventID: r.ID, TS: r.Ts.UTC(), Application: r.Application,
			DataClass: string(*r.DataClass), Decision: string(*r.Decision),
		}
		if r.Model != "" {
			d.Model = &r.Model
		}
		out = append(out, d)
	}
	return out, nil
}

func providers(ctx context.Context, q *dbgen.Queries) ([]ProviderStatus, error) {
	rows, err := q.OverviewProviders(ctx)
	if err != nil {
		return nil, fmt.Errorf("reporting: providers: %w", err)
	}
	out := make([]ProviderStatus, 0, len(rows))
	for _, r := range rows {
		out = append(out, ProviderStatus{ID: r.ID, Slug: r.Slug, Health: string(r.Health), LatencyMS: r.HealthLatencyMs})
	}
	return out, nil
}
