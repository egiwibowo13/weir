// Package catalog manages providers, models and routes.
package catalog

import (
	"context"

	"github.com/weirhq/weir/internal/platform/config"
)

// Service is the only surface other modules may use.
type Service interface {
	// SyncFile makes the catalog match the entities declared in weir.yaml.
	// Entities created in the dashboard are left alone.
	SyncFile(ctx context.Context, file FileCatalog) error
}

// FileCatalog is the catalog declared in weir.yaml, already validated.
type FileCatalog struct {
	Providers map[string]config.Provider
	Models    map[string]config.Model
	Routes    map[string]config.Route
}
