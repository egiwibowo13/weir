package catalog

// The part of Service that other modules use to manage entities. Errors that a
// client can fix are turned into *apierror.Error, like the admin API does.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/catalog/dbgen"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
)

// clientError describes an error the client can fix, or returns nil for any
// other error.
func clientError(err error) *apierror.Error {
	var invalid validationError
	var conflict conflictError
	switch {
	case errors.As(err, &invalid):
		return &apierror.Error{Status: http.StatusBadRequest, Code: "validation_failed", Message: "Check the fields", Fields: invalid}
	case errors.As(err, &conflict):
		return &apierror.Error{Status: http.StatusConflict, Code: conflict.code, Message: conflict.message}
	case errors.Is(err, errNotFound):
		return &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Message: "Not found"}
	case errors.Is(err, errManaged):
		return &apierror.Error{Status: http.StatusConflict, Code: "managed_by_file", Message: "Set in weir.yaml. Change the file to edit it"}
	}
	return nil
}

// forOthers keeps ErrNotFound as it is and turns client errors into
// *apierror.Error.
func forOthers(err error) error {
	if err == nil || errors.Is(err, errNotFound) {
		return err
	}
	if out := clientError(err); out != nil {
		return out
	}
	return err
}

func (s *service) GetProvider(ctx context.Context, id uuid.UUID) (Provider, error) {
	row, err := s.queries().GetProvider(ctx, id)
	if err != nil {
		return Provider{}, forOthers(dbError(err))
	}
	return toProvider(row), nil
}

func (s *service) FindProvider(ctx context.Context, slug string) (Provider, error) {
	row, err := s.queries().GetProviderBySlug(ctx, slug)
	if err != nil {
		return Provider{}, forOthers(dbError(err))
	}
	return toProvider(row), nil
}

func (s *service) FindProviderByKind(ctx context.Context, kind string) (Provider, error) {
	if !slices.Contains([]string{providers.KindOpenAI, providers.KindAnthropic, providers.KindOllama, providers.KindOpenAICompatible}, kind) {
		return Provider{}, ErrNotFound
	}
	row, err := s.queries().GetProviderByKind(ctx, dbgen.ProviderKind(kind))
	if err != nil {
		return Provider{}, forOthers(dbError(err))
	}
	return toProvider(row), nil
}

func (s *service) CopyProvider(ctx context.Context, id uuid.UUID, slug string) (Provider, error) {
	out, err := s.copyProvider(ctx, id, slug)
	return out, forOthers(err)
}

func (s *service) RouteChains(ctx context.Context) (map[uuid.UUID]RouteChain, error) {
	rows, err := s.queries().ListRouteChains(ctx)
	if err != nil {
		return nil, fmt.Errorf("catalog: route chains: %w", err)
	}
	out := make(map[uuid.UUID]RouteChain, len(rows))
	for _, row := range rows {
		out[row.RouteID] = RouteChain{
			PrimaryModelID: row.PrimaryModelID, PrimaryProviderID: row.PrimaryProviderID,
			FallbackModelID: row.FallbackModelID, FallbackProviderID: row.FallbackProviderID,
		}
	}
	return out, nil
}

func (s *service) CreateProvider(ctx context.Context, in NewProvider) (Provider, error) {
	out, err := s.createProvider(ctx, in)
	return out, forOthers(err)
}

func (s *service) DeleteProvider(ctx context.Context, id uuid.UUID) error {
	return forOthers(s.deleteProvider(ctx, id))
}

func (s *service) GetModel(ctx context.Context, id uuid.UUID) (Model, error) {
	row, err := s.queries().GetModel(ctx, id)
	if err != nil {
		return Model{}, forOthers(dbError(err))
	}
	return toModel(row), nil
}

func (s *service) FindModel(ctx context.Context, slug string) (Model, error) {
	row, err := s.queries().GetModelBySlug(ctx, slug)
	if err != nil {
		return Model{}, forOthers(dbError(err))
	}
	return toModel(row), nil
}

func (s *service) CreateModel(ctx context.Context, in NewModel) (Model, error) {
	out, err := s.createModel(ctx, in)
	return out, forOthers(err)
}

func (s *service) DeleteModel(ctx context.Context, id uuid.UUID) error {
	return forOthers(s.deleteModel(ctx, id))
}

func (s *service) GetRoute(ctx context.Context, id uuid.UUID) (Route, error) {
	row, err := s.queries().GetRoute(ctx, id)
	if err != nil {
		return Route{}, forOthers(dbError(err))
	}
	users, err := s.routeUsers(ctx)
	if err != nil {
		return Route{}, err
	}
	return toRoute(row, users), nil
}

func (s *service) CreateRoute(ctx context.Context, in NewRoute) (Route, error) {
	out, err := s.createRoute(ctx, in)
	return out, forOthers(err)
}

func (s *service) DeleteRoute(ctx context.Context, id uuid.UUID) error {
	return forOthers(s.deleteRoute(ctx, id))
}
