package apps

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/apps/dbgen"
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

// Summary implements Service.
func (s *service) Summary(ctx context.Context, id uuid.UUID) (Summary, error) {
	row, err := dbgen.New(s.deps.DB.Pool).GetApplication(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Summary{}, ErrApplicationNotFound
	}
	if err != nil {
		return Summary{}, fmt.Errorf("apps: get application: %w", err)
	}
	return Summary{Name: row.Name, Mode: string(row.Mode), DefaultRouteID: row.DefaultRouteID}, nil
}
