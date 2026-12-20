// Package connect sets up an application in one call: provider, model, route,
// application and key. Each application owns its chain of provider, model and
// route, so a credential is never shared between applications. The module owns
// no tables. It orchestrates the catalog and apps modules through their
// services.
package connect

import (
	"context"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
)

// Service is the only surface other modules may use. It is also the apps.Cleaner
// that removes the chain of a deleted application.
type Service interface {
	apps.Cleaner
	// Connect creates what an application needs to send its first request. When
	// a step fails, what this call created is removed again.
	Connect(ctx context.Context, in Request) (Connection, error)
	// OwnRoute gives an application a route that no other application uses.
	OwnRoute(ctx context.Context, applicationID uuid.UUID) (catalog.Route, error)
	// OwnProvider gives an application a provider, model and route that no other
	// application uses. The credential is copied inside the server.
	OwnProvider(ctx context.Context, applicationID uuid.UUID) (OwnedChain, error)
	// Setup collects what the detail page of an application shows.
	Setup(ctx context.Context, applicationID uuid.UUID) (SetupView, error)
}

// Request is the body of POST /connections. The provider is always new and
// belongs to the application. The key is required unless the provider runs
// locally.
type Request struct {
	ApplicationName string  `json:"application_name"`
	ProviderKind    string  `json:"provider_kind"`
	APIKey          *string `json:"api_key"`
	BaseURL         *string `json:"base_url"`
	Model           string  `json:"model"`
	Mode            string  `json:"mode"`
}

// Connection is what Connect created. Key.Key is shown once.
type Connection struct {
	Application apps.Application `json:"application"`
	Provider    catalog.Provider `json:"provider"`
	Model       catalog.Model    `json:"model"`
	Route       catalog.Route    `json:"route"`
	Key         apps.CreatedKey  `json:"key"`
}

// OwnedChain is the provider, model and route of one application.
type OwnedChain struct {
	Provider catalog.Provider `json:"provider"`
	Model    catalog.Model    `json:"model"`
	Route    catalog.Route    `json:"route"`
}

// SetupView is the data of the application detail page. The SharedWith lists
// name the other applications that use the same route, model or provider. They
// are empty when the application owns its chain.
type SetupView struct {
	Application        apps.Application  `json:"application"`
	Route              *catalog.Route    `json:"route"`
	PrimaryModel       *catalog.Model    `json:"primary_model"`
	FallbackModel      *catalog.Model    `json:"fallback_model"`
	Provider           *catalog.Provider `json:"provider"`
	RouteSharedWith    []string          `json:"route_shared_with"`
	ModelSharedWith    []string          `json:"model_shared_with"`
	ProviderSharedWith []string          `json:"provider_shared_with"`
}
