// Package settings manages organization settings and syncs weir.yaml.
package settings

import (
	"context"

	"github.com/google/uuid"

	"github.com/weirhq/weir/internal/platform/config"
)

// Service is the only surface other modules may use.
type Service interface {
	// Sync applies weir.yaml to the database at startup.
	Sync(ctx context.Context, cfg *config.Config) error
	// DefaultProjectID returns the project that Sync creates.
	DefaultProjectID(ctx context.Context) (uuid.UUID, error)
}
