// Package reporting runs read only queries across modules.
package reporting

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Service is the only surface other modules may use.
type Service interface {
	// Overview sums up the requests of the last range: "24h", "7d" or "30d".
	// It returns ErrUnknownRange for anything else.
	Overview(ctx context.Context, rangeName string) (Overview, error)
	// RouteRequests counts the requests of the last 24 hours by route name.
	// Rate limited requests do not count.
	RouteRequests(ctx context.Context) (map[string]int64, error)
	// DetectionHits24h counts the values found in the last 24 hours by detector
	// type. Rate limited requests hold none.
	DetectionHits24h(ctx context.Context) (map[string]int64, error)
	// ModelLatencyP95 gives the p95 of the model latency of the last 24 hours in
	// milliseconds, for each model that answered.
	ModelLatencyP95(ctx context.Context) (map[uuid.UUID]int32, error)
	// RequestShapes24h groups the requests of the last 24 hours by what a policy
	// judges them by. It holds ids, classes, detector types and counts only.
	RequestShapes24h(ctx context.Context) ([]RequestShape, error)
}

// RequestShape is a group of requests that a policy sees as the same.
type RequestShape struct {
	ApplicationID uuid.UUID
	Mode          string
	Route         string
	DataClass     string
	Types         []string // detector types, sorted, each once
	Count         int64
}

// ErrUnknownRange is returned for a range that does not exist.
var ErrUnknownRange = errors.New("reporting: unknown range")

// Metric is a count of the range and of the range before it.
type Metric struct {
	Value    int64 `json:"value"`
	Previous int64 `json:"previous"`
}

// TrafficBucket counts the requests of one hour or day by decision. Allowed
// holds every request that was not masked, kept local, blocked or rate limited.
type TrafficBucket struct {
	Start     time.Time `json:"start"`
	Allowed   int64     `json:"allowed"`
	Masked    int64     `json:"masked"`
	KeptLocal int64     `json:"kept_local"`
	Blocked   int64     `json:"blocked"`
}

// DetectionTotal counts the values of one type that were found.
type DetectionTotal struct {
	Type      string `json:"type"`
	Count     int64  `json:"count"`
	DataClass string `json:"data_class"`
}

// RecentDecision is one of the latest requests.
type RecentDecision struct {
	EventID     string    `json:"event_id"`
	TS          time.Time `json:"ts"`
	Application string    `json:"application"`
	DataClass   string    `json:"data_class"`
	Decision    string    `json:"decision"`
	Model       *string   `json:"model"`
}

// ProviderStatus is the health of an enabled provider.
type ProviderStatus struct {
	ID        uuid.UUID `json:"id"`
	Slug      string    `json:"slug"`
	Health    string    `json:"health"`
	LatencyMS *int32    `json:"latency_ms"`
}

// Overview is the data of the Overview page. It holds counts and names only.
type Overview struct {
	// HasRequests is false until the first request was ever recorded.
	HasRequests bool   `json:"has_requests"`
	Requests    Metric `json:"requests"`
	// Protected counts masked, kept local and blocked requests. Its share is
	// measured against the requests that were not rate limited.
	Protected Metric `json:"protected"`
	KeptLocal Metric `json:"kept_local"`
	Blocked   Metric `json:"blocked"`
	// EstimatedCostUSD is nil while no request of the range has a cost.
	EstimatedCostUSD *string          `json:"estimated_cost_usd"`
	Traffic          []TrafficBucket  `json:"traffic"`
	TopDetections    []DetectionTotal `json:"top_detections"`
	Recent           []RecentDecision `json:"recent"`
	Providers        []ProviderStatus `json:"providers"`
	OverheadP95MS    *int32           `json:"overhead_p95_ms"`
}
