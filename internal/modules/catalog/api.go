// Package catalog manages providers, models and routes.
package catalog

import (
	"context"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/platform/config"
)

// Service is the only surface other modules may use.
type Service interface {
	// SyncFile makes the catalog match the entities declared in weir.yaml.
	// Entities created in the dashboard are left alone.
	SyncFile(ctx context.Context, file FileCatalog) error
	// Resolve finds where requests for a route name, or else a model slug, go.
	// It returns ErrRouteNotFound when neither is usable.
	Resolve(ctx context.Context, name string) (*Target, error)
	// RouteNames lists the routes that can be served.
	RouteNames(ctx context.Context) ([]string, error)
	// Routes lists the servable routes by name, with the model each starts
	// with.
	Routes(ctx context.Context) ([]RouteModel, error)
	// Names returns the display names of models and the slugs of providers,
	// disabled ones included. Unknown and deleted IDs are left out.
	Names(ctx context.Context, models, providers []uuid.UUID) (modelNames, providerNames map[uuid.UUID]string, err error)
	// RouteName returns the name of a route that can be served, or an empty
	// string when the route is unknown or disabled.
	RouteName(ctx context.Context, id uuid.UUID) (string, error)
}

// RouteModel says what the primary model of a route may receive, and how its
// provider keeps data.
type RouteModel struct {
	Route         string
	MaxClass      string
	ZeroRetention string
}

// Alerts records that something needs the attention of an admin. The usage
// module implements it.
type Alerts interface {
	// OpenAlert does nothing while an alert of the same kind is open for refID.
	OpenAlert(ctx context.Context, kind, severity, message, refType string, refID uuid.UUID) error
	// ResolveAlerts closes the open alerts of a kind for refID.
	ResolveAlerts(ctx context.Context, kind string, refID uuid.UUID) error
}

// Applications says which applications use a route by default. The apps module
// implements it.
type Applications interface {
	// DefaultRouteUsers names the applications of each route.
	DefaultRouteUsers(ctx context.Context) (map[uuid.UUID][]string, error)
	// ReleaseDefaultRoute takes a route away from deleted applications, so that
	// it can be removed.
	ReleaseDefaultRoute(ctx context.Context, routeID uuid.UUID) error
}

// Traffic reads what the last 24 hours of requests say about routes and models.
// The reporting module implements it.
type Traffic interface {
	// RouteRequests counts the requests by route name.
	RouteRequests(ctx context.Context) (map[string]int64, error)
	// ModelLatencyP95 gives the p95 model latency in milliseconds by model.
	ModelLatencyP95(ctx context.Context) (map[uuid.UUID]int32, error)
}

// FileCatalog is the catalog declared in weir.yaml, already validated.
type FileCatalog struct {
	Providers map[string]config.Provider
	Models    map[string]config.Model
	Routes    map[string]config.Route
}
