// Package catalog manages providers, models and routes.
package catalog

import (
	"context"
	"errors"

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
	// ResolveFor is Resolve for a client of an application. A route name works
	// as before. A model works by its slug or by the name its provider uses,
	// but only if the application was given it or its default route uses it.
	ResolveFor(ctx context.Context, name string, allowed []uuid.UUID, defaultRoute *uuid.UUID) (*Target, error)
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

	// The methods below manage entities for the connect module. They check the
	// values like the admin API does and record the same audit events. Invalid
	// values and name conflicts come back as *apierror.Error. A missing entity
	// is ErrNotFound.

	// GetProvider reads a provider. It never carries the credential.
	GetProvider(ctx context.Context, id uuid.UUID) (Provider, error)
	// FindProvider reads a provider by its slug.
	FindProvider(ctx context.Context, slug string) (Provider, error)
	// FindProviderByKind reads a provider of a kind, one with a verified posture
	// first. It returns ErrNotFound when there is none.
	FindProviderByKind(ctx context.Context, kind string) (Provider, error)
	CreateProvider(ctx context.Context, in NewProvider) (Provider, error)
	// CopyProvider makes a new provider with the settings and the encrypted
	// credential of another one. The credential never leaves the module. The copy
	// is not marked as verified.
	CopyProvider(ctx context.Context, id uuid.UUID, slug string) (Provider, error)
	DeleteProvider(ctx context.Context, id uuid.UUID) error
	// RouteChains maps each route to the models and providers it uses.
	RouteChains(ctx context.Context) (map[uuid.UUID]RouteChain, error)
	GetModel(ctx context.Context, id uuid.UUID) (Model, error)
	// FindModel reads a model by its slug.
	FindModel(ctx context.Context, slug string) (Model, error)
	CreateModel(ctx context.Context, in NewModel) (Model, error)
	DeleteModel(ctx context.Context, id uuid.UUID) error
	GetRoute(ctx context.Context, id uuid.UUID) (Route, error)
	CreateRoute(ctx context.Context, in NewRoute) (Route, error)
	DeleteRoute(ctx context.Context, id uuid.UUID) error
}

// ErrNotFound is returned for a provider, model or route that does not exist.
var ErrNotFound = errors.New("catalog: not found")

// Provider is a provider as the admin API shows it, without credentials.
type Provider = providerView

// Model is a model as the admin API shows it.
type Model = modelView

// Route is a route as the admin API shows it.
type Route = routeView

// NewProvider holds the values of a new provider.
type NewProvider = newProvider

// NewModel holds the values of a new model.
type NewModel = newModel

// NewRoute holds the values of a new route.
type NewRoute = newRoute

// PostureInput holds the data policy values of a new provider.
type PostureInput = postureInput

// RouteChain names the models of a route and the provider of each.
type RouteChain struct {
	PrimaryModelID     uuid.UUID
	PrimaryProviderID  uuid.UUID
	FallbackModelID    *uuid.UUID
	FallbackProviderID *uuid.UUID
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
