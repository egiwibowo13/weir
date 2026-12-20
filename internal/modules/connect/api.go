// Package connect sets up an application in one call: provider, model, route,
// application and key. It owns no tables. It orchestrates the catalog and apps
// modules through their services.
package connect

import (
	"context"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
)

// Service is the only surface other modules may use.
type Service interface {
	// Connect creates what an application needs to send its first request. When
	// a step fails, what this call created is removed again.
	Connect(ctx context.Context, in Request) (Connection, error)
	// OwnRoute gives an application a route that no other application uses.
	OwnRoute(ctx context.Context, applicationID uuid.UUID) (catalog.Route, error)
	// Setup collects what the detail page of an application shows.
	Setup(ctx context.Context, applicationID uuid.UUID) (SetupView, error)
}

// Request is the body of POST /connections. Give provider_id to use a provider
// that exists, or provider_kind with the credentials of a new one.
type Request struct {
	ApplicationName string     `json:"application_name"`
	ProviderID      *uuid.UUID `json:"provider_id"`
	ProviderKind    string     `json:"provider_kind"`
	APIKey          *string    `json:"api_key"`
	BaseURL         *string    `json:"base_url"`
	Model           string     `json:"model"`
	Mode            string     `json:"mode"`
}

// Connection is what Connect created or reused. Key.Key is shown once.
type Connection struct {
	Application    apps.Application `json:"application"`
	Provider       catalog.Provider `json:"provider"`
	ProviderReused bool             `json:"provider_reused"`
	Model          catalog.Model    `json:"model"`
	Route          catalog.Route    `json:"route"`
	Key            apps.CreatedKey  `json:"key"`
}

// SetupView is the data of the application detail page.
type SetupView struct {
	Application     apps.Application  `json:"application"`
	Route           *catalog.Route    `json:"route"`
	PrimaryModel    *catalog.Model    `json:"primary_model"`
	FallbackModel   *catalog.Model    `json:"fallback_model"`
	Provider        *catalog.Provider `json:"provider"`
	RouteSharedWith []string          `json:"route_shared_with"`
}
