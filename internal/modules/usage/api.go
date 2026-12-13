// Package usage tracks rate limits, usage, cost, budgets and alerts.
package usage

import (
	"context"

	"github.com/google/uuid"
)

// Service is the only surface other modules may use.
type Service interface {
	// OpenAlert records an alert, unless one of the same kind is already open
	// for refID. The message must not hold sensitive data.
	OpenAlert(ctx context.Context, kind, severity, message, refType string, refID uuid.UUID) error
	// ResolveAlerts closes the open alerts of a kind for refID.
	ResolveAlerts(ctx context.Context, kind string, refID uuid.UUID) error
}
