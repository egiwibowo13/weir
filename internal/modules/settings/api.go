// Package settings manages organization settings and syncs weir.yaml.
package settings

import (
	"context"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/platform/config"
)

// Service is the only surface other modules may use.
type Service interface {
	// Sync applies weir.yaml to the database at startup.
	Sync(ctx context.Context, cfg *config.Config) error
	// DefaultProjectID returns the project that Sync creates.
	DefaultProjectID(ctx context.Context) (uuid.UUID, error)
	// DetectorPacks returns the detector packs in effect: those of weir.yaml
	// when it sets them, otherwise what is stored for the dashboard. Nil means
	// none are stored.
	DetectorPacks(ctx context.Context) ([]string, error)
	// Timezone returns the IANA timezone of the organization.
	Timezone(ctx context.Context) (string, error)
}
