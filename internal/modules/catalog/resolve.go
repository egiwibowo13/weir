package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/catalog/dbgen"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
)

// Defaults for a request that names a model instead of a route. They match the
// route defaults.
const (
	directTimeout = 30 * time.Second
	directRetries = 2
)

// adapterKey changes when a provider is edited, so a new adapter is built.
type adapterKey struct {
	id            uuid.UUID
	kind, baseURL string
	credentials   string // ciphertext
}

// Resolve implements Service.
func (s *service) Resolve(ctx context.Context, name string) (*Target, error) {
	return s.resolve(ctx, name, func(q *dbgen.Queries) (*Target, error) { return s.resolveModel(ctx, q, name) })
}

// ResolveFor implements Service.
func (s *service) ResolveFor(ctx context.Context, name string, allowed []uuid.UUID, defaultRoute *uuid.UUID) (*Target, error) {
	return s.resolve(ctx, name, func(q *dbgen.Queries) (*Target, error) {
		if allowed == nil {
			allowed = []uuid.UUID{}
		}
		row, err := q.GetModelTargetForApplication(ctx, dbgen.GetModelTargetForApplicationParams{
			Name: name, Allowed: allowed, Route: defaultRoute,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRouteNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("catalog: find model: %w", err)
		}
		return s.directTarget(name, row.Model, row.Provider)
	})
}

// resolve finds a route by its name. Without one, other finds what the name
// means as a model.
func (s *service) resolve(ctx context.Context, name string, other func(*dbgen.Queries) (*Target, error)) (*Target, error) {
	q := dbgen.New(s.deps.DB.Pool)
	route, err := q.GetRouteByName(ctx, name)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return other(q)
	case err != nil:
		return nil, fmt.Errorf("catalog: find route: %w", err)
	}

	target := &Target{
		Name: route.Name, Timeout: time.Duration(route.TimeoutMs) * time.Millisecond,
		MaxRetries: int(route.MaxRetries), wait: s.wait,
	}
	primary, err := s.modelTarget(ctx, q, route.PrimaryModelID)
	if err != nil {
		return nil, err
	}
	target.Primary = *primary
	if route.FallbackModelID != nil {
		fallback, err := s.modelTarget(ctx, q, *route.FallbackModelID)
		switch {
		case err == nil:
			target.Fallback = fallback
		case !errors.Is(err, ErrRouteNotFound): // a disabled fallback is simply absent
			return nil, err
		}
	}
	return target, nil
}

func (s *service) resolveModel(ctx context.Context, q *dbgen.Queries, slug string) (*Target, error) {
	row, err := q.GetModelTargetBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRouteNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("catalog: find model: %w", err)
	}
	return s.directTarget(slug, row.Model, row.Provider)
}

// directTarget is a request for one model, with no route around it.
func (s *service) directTarget(name string, m dbgen.Model, p dbgen.Provider) (*Target, error) {
	model, err := s.build(m, p)
	if err != nil {
		return nil, err
	}
	return &Target{Name: name, Primary: *model, Timeout: directTimeout, MaxRetries: directRetries, wait: s.wait}, nil
}

func (s *service) modelTarget(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (*ModelTarget, error) {
	row, err := q.GetModelTarget(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRouteNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("catalog: find model: %w", err)
	}
	return s.build(row.Model, row.Provider)
}

func (s *service) build(m dbgen.Model, p dbgen.Provider) (*ModelTarget, error) {
	adapter, err := s.adapter(p)
	if err != nil {
		return nil, fmt.Errorf("catalog: provider %s: %w", p.Slug, err)
	}
	return &ModelTarget{
		ModelID: m.ID, Slug: m.Slug, ProviderModel: m.ProviderModel, DisplayName: m.DisplayName,
		MaxClass: string(m.MaxClass), PriceIn: m.PriceInPerMtok, PriceOut: m.PriceOutPerMtok,
		ProviderID: p.ID, ProviderSlug: p.Slug, ProviderKind: string(p.Kind), Location: p.Location,
		ZeroRetention: string(p.ZeroRetention), TrainingUse: string(p.TrainingUse),
		Down: p.Health == dbgen.HealthStatusDown, Adapter: adapter,
	}, nil
}

func (s *service) adapter(p dbgen.Provider) (providers.Provider, error) {
	var baseURL string
	if p.BaseUrl != nil {
		baseURL = *p.BaseUrl
	}
	key := adapterKey{id: p.ID, kind: string(p.Kind), baseURL: baseURL, credentials: string(p.CredentialsEnc)}
	if cached, ok := s.adapters.Load(key); ok {
		return cached.(providers.Provider), nil
	}
	var apiKey []byte
	if len(p.CredentialsEnc) > 0 {
		var err error
		if apiKey, err = s.deps.Crypto.Decrypt(p.CredentialsEnc); err != nil {
			return nil, fmt.Errorf("credential: %w", err)
		}
	}
	var built providers.Provider
	if string(p.Kind) == providers.KindAnthropic {
		built = providers.NewAnthropic(providers.AnthropicConfig{BaseURL: baseURL, APIKey: string(apiKey), Client: s.client})
	} else {
		var err error
		built, err = providers.NewOpenAI(providers.OpenAIConfig{
			Kind: string(p.Kind), BaseURL: baseURL, APIKey: string(apiKey), Client: s.client,
		})
		if err != nil {
			return nil, err
		}
	}
	s.adapters.Store(key, built)
	return built, nil
}

// RouteNames implements Service.
func (s *service) RouteNames(ctx context.Context) ([]string, error) {
	names, err := dbgen.New(s.deps.DB.Pool).ListRouteNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("catalog: list routes: %w", err)
	}
	return names, nil
}

// Routes implements Service.
func (s *service) Routes(ctx context.Context) ([]RouteModel, error) {
	rows, err := dbgen.New(s.deps.DB.Pool).ListRouteModels(ctx)
	if err != nil {
		return nil, fmt.Errorf("catalog: list route models: %w", err)
	}
	out := make([]RouteModel, len(rows))
	for i, r := range rows {
		out[i] = RouteModel{Route: r.Name, MaxClass: string(r.MaxClass), ZeroRetention: string(r.ZeroRetention)}
	}
	return out, nil
}

// RouteName implements Service.
func (s *service) RouteName(ctx context.Context, id uuid.UUID) (string, error) {
	name, err := dbgen.New(s.deps.DB.Pool).GetRouteName(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("catalog: route name: %w", err)
	}
	return name, nil
}
