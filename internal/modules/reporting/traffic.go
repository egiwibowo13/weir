package reporting

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/reporting/dbgen"
)

const trafficWindow = 24 * time.Hour

// RouteRequests implements Service.
func (s service) RouteRequests(ctx context.Context) (map[string]int64, error) {
	until := s.deps.Clock.Now().UTC().Truncate(time.Microsecond)
	rows, err := dbgen.New(s.deps.DB.Pool).RouteRequests24h(ctx, dbgen.RouteRequests24hParams{
		Since: until.Add(-trafficWindow), Until: until,
	})
	if err != nil {
		return nil, fmt.Errorf("reporting: route requests: %w", err)
	}
	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		out[row.RouteName] = row.Requests
	}
	return out, nil
}

// ModelLatencyP95 implements Service.
func (s service) ModelLatencyP95(ctx context.Context) (map[uuid.UUID]int32, error) {
	until := s.deps.Clock.Now().UTC().Truncate(time.Microsecond)
	rows, err := dbgen.New(s.deps.DB.Pool).ModelLatencyP95(ctx, dbgen.ModelLatencyP95Params{
		Since: until.Add(-trafficWindow), Until: until,
	})
	if err != nil {
		return nil, fmt.Errorf("reporting: model latency: %w", err)
	}
	out := make(map[uuid.UUID]int32, len(rows))
	for _, row := range rows {
		out[row.ModelID] = row.P95Ms
	}
	return out, nil
}

// DetectionHits24h implements Service.
func (s service) DetectionHits24h(ctx context.Context) (map[string]int64, error) {
	until := s.deps.Clock.Now().UTC().Truncate(time.Microsecond)
	rows, err := dbgen.New(s.deps.DB.Pool).DetectionHits24h(ctx, dbgen.DetectionHits24hParams{
		Since: until.Add(-trafficWindow), Until: until,
	})
	if err != nil {
		return nil, fmt.Errorf("reporting: detection hits: %w", err)
	}
	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		out[row.Type] = row.Total
	}
	return out, nil
}

// RequestShapes24h implements Service.
func (s service) RequestShapes24h(ctx context.Context) ([]RequestShape, error) {
	until := s.deps.Clock.Now().UTC().Truncate(time.Microsecond)
	rows, err := dbgen.New(s.deps.DB.Pool).RequestShapes24h(ctx, dbgen.RequestShapes24hParams{
		Since: until.Add(-trafficWindow), Until: until,
	})
	if err != nil {
		return nil, fmt.Errorf("reporting: request shapes: %w", err)
	}
	out := make([]RequestShape, len(rows))
	for i, row := range rows {
		out[i] = RequestShape{
			ApplicationID: row.ApplicationID, Mode: row.Mode, Route: row.RouteName,
			DataClass: row.DataClass, Types: row.Types, Count: row.Total,
		}
	}
	return out, nil
}
