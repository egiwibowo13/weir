// Package settings manages organization settings and syncs weir.yaml.
package settings

import (
	"context"

	"github.com/weirhq/weir/internal/platform/config"
)

// Service is the only surface other modules may use.
type Service interface {
	// Sync applies weir.yaml to the database at startup.
	Sync(ctx context.Context, cfg *config.Config) error
}
