package apps

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/weirhq/weir/internal/modules/apps/dbgen"
)

// Names implements Service.
func (s *service) Names(ctx context.Context, applications, keys []uuid.UUID) (map[uuid.UUID]string, map[uuid.UUID]KeyLabel, error) {
	q := dbgen.New(s.deps.DB.Pool)
	names, labels := map[uuid.UUID]string{}, map[uuid.UUID]KeyLabel{}
	if len(applications) > 0 {
		rows, err := q.ListApplicationNames(ctx, applications)
		if err != nil {
			return nil, nil, fmt.Errorf("apps: name applications: %w", err)
		}
		for _, row := range rows {
			names[row.ID] = row.Name
		}
	}
	if len(keys) > 0 {
		rows, err := q.ListKeyLabels(ctx, keys)
		if err != nil {
			return nil, nil, fmt.Errorf("apps: name keys: %w", err)
		}
		for _, row := range rows {
			labels[row.ID] = KeyLabel{Name: row.Name, Last4: row.Last4}
		}
	}
	return names, labels, nil
}
