package apps

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// DefaultRouteUsers names the applications that use each route by default.
func (s *service) DefaultRouteUsers(ctx context.Context) (map[uuid.UUID][]string, error) {
	rows, err := s.queries().ListDefaultRouteUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("apps: route users: %w", err)
	}
	out := map[uuid.UUID][]string{}
	for _, r := range rows {
		out[r.RouteID] = append(out[r.RouteID], r.Name)
	}
	return out, nil
}

// DefaultRouteUsers names the applications that use each route by default.
func (m *Module) DefaultRouteUsers(ctx context.Context) (map[uuid.UUID][]string, error) {
	return m.svc.DefaultRouteUsers(ctx)
}

// ReleaseDefaultRoute takes a route away from deleted applications, which keep
// their rows.
func (m *Module) ReleaseDefaultRoute(ctx context.Context, routeID uuid.UUID) error {
	if err := m.svc.queries().ReleaseDeletedDefaultRoute(ctx, routeID); err != nil {
		return fmt.Errorf("apps: release route: %w", err)
	}
	return nil
}
