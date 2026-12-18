package catalog

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/catalog/dbgen"
)

// Names implements Service.
func (s *service) Names(ctx context.Context, models, providers []uuid.UUID) (modelNames, providerNames map[uuid.UUID]string, err error) {
	q := dbgen.New(s.deps.DB.Pool)
	modelNames, providerNames = map[uuid.UUID]string{}, map[uuid.UUID]string{}
	if len(models) > 0 {
		rows, err := q.ListModelNames(ctx, models)
		if err != nil {
			return nil, nil, fmt.Errorf("catalog: name models: %w", err)
		}
		for _, row := range rows {
			modelNames[row.ID] = row.DisplayName
		}
	}
	if len(providers) > 0 {
		rows, err := q.ListProviderNames(ctx, providers)
		if err != nil {
			return nil, nil, fmt.Errorf("catalog: name providers: %w", err)
		}
		for _, row := range rows {
			providerNames[row.ID] = row.Slug
		}
	}
	return modelNames, providerNames, nil
}
