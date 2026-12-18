package catalog

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/catalog/dbgen"
)

type service struct {
	deps     Deps
	client   *http.Client // shared by all adapters
	adapters sync.Map     // adapterKey to providers.Provider
	wait     func(context.Context, time.Duration) error
	apps     Applications // nil: no application uses a route
	alerts   Alerts       // nil: no alerts to close
	traffic  Traffic      // nil: no figures
}

// SyncFile applies the file in one transaction. Entities that left the file are
// disabled, not deleted, because other rows may refer to them.
func (s *service) SyncFile(ctx context.Context, file FileCatalog) error {
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		providers, err := s.syncProviders(ctx, q, file)
		if err != nil {
			return err
		}
		models, err := syncModels(ctx, q, file, providers)
		if err != nil {
			return err
		}
		return syncRoutes(ctx, q, file, models)
	})
	if err != nil {
		return fmt.Errorf("catalog: sync file: %w", err)
	}
	return nil
}

func (s *service) syncProviders(ctx context.Context, q *dbgen.Queries, file FileCatalog) (map[string]uuid.UUID, error) {
	ids := map[string]uuid.UUID{}
	// A sorted order keeps concurrent instances from deadlocking.
	for _, slug := range slices.Sorted(maps.Keys(file.Providers)) {
		p := file.Providers[slug]
		var credentials []byte
		if p.APIKey != "" {
			credentials = s.deps.Crypto.Encrypt([]byte(p.APIKey.Reveal()))
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, fmt.Errorf("new id: %w", err)
		}
		row, err := q.UpsertProvider(ctx, dbgen.UpsertProviderParams{
			ID: id, Slug: slug, Kind: dbgen.ProviderKind(p.Kind), BaseUrl: optional(p.BaseURL),
			CredentialsEnc: credentials, Location: p.Posture.Location,
			ZeroRetention: dbgen.ZdrStatus(p.Posture.ZeroRetention), TrainingUse: dbgen.TriState(p.Posture.TrainingUse),
			PostureSourceUrl: optional(p.Posture.SourceURL), ManagedByFile: true, Enabled: true,
		})
		if err != nil {
			return nil, fmt.Errorf("provider %s: %w", slug, err)
		}
		ids[slug] = row.ID
	}
	if err := q.DisableFileProviders(ctx, keys(file.Providers)); err != nil {
		return nil, fmt.Errorf("disable providers: %w", err)
	}
	return ids, nil
}

func syncModels(ctx context.Context, q *dbgen.Queries, file FileCatalog, providers map[string]uuid.UUID) (map[string]uuid.UUID, error) {
	ids := map[string]uuid.UUID{}
	for _, slug := range slices.Sorted(maps.Keys(file.Models)) {
		m := file.Models[slug]
		priceIn, err := price(m.PriceInPerMTok)
		if err != nil {
			return nil, fmt.Errorf("model %s: %w", slug, err)
		}
		priceOut, err := price(m.PriceOutPerMTok)
		if err != nil {
			return nil, fmt.Errorf("model %s: %w", slug, err)
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, fmt.Errorf("new id: %w", err)
		}
		row, err := q.UpsertModel(ctx, dbgen.UpsertModelParams{
			ID: id, Slug: slug, ProviderID: providers[m.Provider], ProviderModel: m.Model,
			DisplayName: m.DisplayName, MaxClass: dbgen.DataClass(m.MaxClass),
			PriceInPerMtok: priceIn, PriceOutPerMtok: priceOut, Enabled: true, ManagedByFile: true,
		})
		if err != nil {
			return nil, fmt.Errorf("model %s: %w", slug, err)
		}
		ids[slug] = row.ID
	}
	if err := q.DisableFileModels(ctx, keys(file.Models)); err != nil {
		return nil, fmt.Errorf("disable models: %w", err)
	}
	return ids, nil
}

func syncRoutes(ctx context.Context, q *dbgen.Queries, file FileCatalog, models map[string]uuid.UUID) error {
	for _, name := range slices.Sorted(maps.Keys(file.Routes)) {
		r := file.Routes[name]
		var fallback *uuid.UUID
		if r.Fallback != "" {
			id := models[r.Fallback]
			fallback = &id
		}
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("new id: %w", err)
		}
		_, err = q.UpsertRoute(ctx, dbgen.UpsertRouteParams{
			ID: id, Name: name, PrimaryModelID: models[r.Primary], FallbackModelID: fallback,
			TimeoutMs: int32(*r.TimeoutMS), MaxRetries: int32(*r.MaxRetries), //nolint:gosec // bounded by config validation
			ManagedByFile: true, Enabled: true,
		})
		if err != nil {
			return fmt.Errorf("route %s: %w", name, err)
		}
	}
	if err := q.DisableFileRoutes(ctx, keys(file.Routes)); err != nil {
		return fmt.Errorf("disable routes: %w", err)
	}
	return nil
}

// keys returns a list that is never nil. A nil list becomes SQL NULL, which
// would disable nothing when a section of the file is emptied.
func keys[V any](m map[string]V) []string {
	return slices.AppendSeq([]string{}, maps.Keys(m))
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// price returns nil for an unknown price.
func price(s string) (*decimal.Decimal, error) {
	if s == "" {
		return nil, nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return nil, fmt.Errorf("price: %w", err)
	}
	return &d, nil
}
