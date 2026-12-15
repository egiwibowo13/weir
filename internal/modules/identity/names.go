package identity

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// Names implements Service.
func (s *service) Names(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := s.queries().ListAdminNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("identity: name admins: %w", err)
	}
	names := make(map[uuid.UUID]string, len(rows))
	for _, row := range rows {
		names[row.ID] = row.Name
	}
	return names, nil
}
