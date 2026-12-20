package connect

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
)

const (
	defaultMode     = "balanced"
	defaultClass    = "internal"
	maxSlugChars    = 100
	suffixRoom      = 6 // room for "-99" style suffixes
	maxRouteTries   = 50
	rollbackTimeout = 10 * time.Second
	maxModelChars   = 200
)

var (
	badSlugChars  = regexp.MustCompile(`[^a-z0-9_.:-]+`)
	badSlugPrefix = regexp.MustCompile(`^[^a-z0-9]+`)
)

type service struct {
	deps Deps
}

// slugOf turns a name into an ID that routes and models accept: lowercase
// letters, digits, underscores, dots, colons and dashes, starting with a letter
// or a digit.
func slugOf(name, fallback string, limit int) string {
	slug := badSlugChars.ReplaceAllString(strings.ToLower(name), "-")
	slug = badSlugPrefix.ReplaceAllString(slug, "")
	if len(slug) > limit {
		slug = slug[:limit]
	}
	if slug == "" {
		return fallback
	}
	return slug
}

func invalid(fields map[string]string) *apierror.Error {
	return &apierror.Error{Status: http.StatusBadRequest, Code: "validation_failed", Message: "Check the fields", Fields: fields}
}

// undo holds the steps that remove what a call created.
type undo struct {
	steps []func(context.Context) error
}

func (u *undo) add(step func(context.Context) error) { u.steps = append(u.steps, step) }

// run removes in reverse order. It keeps going after a failure and logs it
// without detail.
func (u *undo) run(ctx context.Context, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()
	for i := len(u.steps) - 1; i >= 0; i-- {
		if err := u.steps[i](ctx); err != nil {
			logger.ErrorContext(ctx, "connect rollback step failed", slog.Int("step", i))
		}
	}
}

func (s *service) Connect(ctx context.Context, in Request) (out Connection, err error) {
	in.ApplicationName = strings.TrimSpace(in.ApplicationName)
	in.Model = strings.TrimSpace(in.Model)
	in.ProviderKind = strings.TrimSpace(in.ProviderKind)
	if in.Mode == "" {
		in.Mode = defaultMode
	}
	fields := map[string]string{}
	if in.ProviderID == nil && in.ProviderKind == "" {
		fields["provider_kind"] = "Choose a provider"
	}
	if n := utf8.RuneCountInString(in.Model); n == 0 || n > maxModelChars {
		fields["model"] = "Required, at most 200 characters"
	}
	if len(fields) > 0 {
		return Connection{}, invalid(fields)
	}

	var rollback undo
	defer func() {
		if err != nil {
			rollback.run(ctx, s.deps.Logger)
		}
	}()

	provider, reused, err := s.provider(ctx, in, &rollback)
	if err != nil {
		return Connection{}, err
	}
	model, err := s.model(ctx, in.Model, provider.ID, &rollback)
	if err != nil {
		return Connection{}, err
	}
	route, err := s.newRoute(ctx, in.ApplicationName, model.ID, nil, nil, nil, &rollback)
	if err != nil {
		return Connection{}, err
	}
	app, err := s.deps.Apps.CreateApplication(ctx, apps.NewApplication{
		Name: in.ApplicationName, Mode: in.Mode, DefaultRouteID: &route.ID,
	})
	if err != nil {
		return Connection{}, fmt.Errorf("connect: create application: %w", err)
	}
	rollback.add(func(ctx context.Context) error { return s.deps.Apps.DeleteApplication(ctx, app.ID) })
	key, err := s.deps.Apps.CreateKey(ctx, app.ID, apps.NewKey{Name: "default", Kind: "live"})
	if err != nil {
		return Connection{}, fmt.Errorf("connect: create key: %w", err)
	}
	app.KeyCount = 1
	return Connection{Application: app, Provider: provider, ProviderReused: reused, Model: model, Route: route, Key: key}, nil
}

// provider finds the provider to use, or creates one. A provider that exists is
// used as it is, and its credentials are never replaced.
func (s *service) provider(ctx context.Context, in Request, rollback *undo) (provider catalog.Provider, reused bool, err error) {
	if in.ProviderID != nil {
		provider, err = s.deps.Catalog.GetProvider(ctx, *in.ProviderID)
		if errors.Is(err, catalog.ErrNotFound) {
			return catalog.Provider{}, false, invalid(map[string]string{"provider_id": "Choose a provider"})
		}
		return provider, true, err
	}
	provider, err = s.deps.Catalog.FindProvider(ctx, in.ProviderKind)
	if err == nil {
		return provider, true, nil
	}
	if !errors.Is(err, catalog.ErrNotFound) {
		return catalog.Provider{}, false, err
	}
	provider, err = s.deps.Catalog.CreateProvider(ctx, catalog.NewProvider{
		Slug: in.ProviderKind, Kind: in.ProviderKind, BaseURL: in.BaseURL, APIKey: in.APIKey,
	})
	if err != nil {
		return catalog.Provider{}, false, err
	}
	rollback.add(func(ctx context.Context) error { return s.deps.Catalog.DeleteProvider(ctx, provider.ID) })
	return provider, false, nil
}

// model finds the model with the slug of the name, or creates it.
func (s *service) model(ctx context.Context, name string, providerID uuid.UUID, rollback *undo) (catalog.Model, error) {
	slug := slugOf(name, "model", maxSlugChars)
	model, err := s.deps.Catalog.FindModel(ctx, slug)
	if err == nil {
		return model, nil
	}
	if !errors.Is(err, catalog.ErrNotFound) {
		return catalog.Model{}, err
	}
	model, err = s.deps.Catalog.CreateModel(ctx, catalog.NewModel{
		Slug: slug, ProviderID: providerID, ProviderModel: name, DisplayName: name, MaxClass: defaultClass,
	})
	if err != nil {
		return catalog.Model{}, err
	}
	rollback.add(func(ctx context.Context) error { return s.deps.Catalog.DeleteModel(ctx, model.ID) })
	return model, nil
}

// newRoute creates a route named after the application. A name that is taken
// gets the suffix -2, -3 and so on.
func (s *service) newRoute(ctx context.Context, application string, primary uuid.UUID, fallback *uuid.UUID,
	timeoutMS, retries *int32, rollback *undo,
) (catalog.Route, error) {
	base := slugOf(application, "app", maxSlugChars-suffixRoom)
	for i := 1; i <= maxRouteTries; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		route, err := s.deps.Catalog.CreateRoute(ctx, catalog.NewRoute{
			Name: name, PrimaryModelID: primary, FallbackModelID: fallback, TimeoutMS: timeoutMS, MaxRetries: retries,
		})
		var apiErr *apierror.Error
		if errors.As(err, &apiErr) && apiErr.Code == "name_taken" {
			continue
		}
		if err != nil {
			return catalog.Route{}, err
		}
		rollback.add(func(ctx context.Context) error { return s.deps.Catalog.DeleteRoute(ctx, route.ID) })
		return route, nil
	}
	return catalog.Route{}, &apierror.Error{Status: http.StatusConflict, Code: "name_taken", Message: "No free route name was found"}
}

func (s *service) OwnRoute(ctx context.Context, applicationID uuid.UUID) (route catalog.Route, err error) {
	app, err := s.deps.Apps.GetApplication(ctx, applicationID)
	if err != nil {
		return catalog.Route{}, err
	}
	if app.DefaultRouteID == nil {
		return catalog.Route{}, &apierror.Error{Status: http.StatusConflict, Code: "no_route", Message: "This application has no route"}
	}
	current, err := s.deps.Catalog.GetRoute(ctx, *app.DefaultRouteID)
	if err != nil {
		return catalog.Route{}, err
	}
	users, err := s.deps.Apps.DefaultRouteUsers(ctx)
	if err != nil {
		return catalog.Route{}, err
	}
	if len(others(users[current.ID], app.Name)) == 0 {
		return current, nil
	}
	var rollback undo
	defer func() {
		if err != nil {
			rollback.run(ctx, s.deps.Logger)
		}
	}()
	route, err = s.newRoute(ctx, app.Name, current.PrimaryModelID, current.FallbackModelID,
		&current.TimeoutMS, &current.MaxRetries, &rollback)
	if err != nil {
		return catalog.Route{}, err
	}
	if _, err = s.deps.Apps.SetDefaultRoute(ctx, app.ID, route.ID); err != nil {
		return catalog.Route{}, fmt.Errorf("connect: set route: %w", err)
	}
	return route, nil
}

// others drops the name of the application itself.
func others(names []string, self string) []string {
	out := []string{}
	for _, n := range names {
		if n != self {
			out = append(out, n)
		}
	}
	return out
}

func (s *service) Setup(ctx context.Context, applicationID uuid.UUID) (SetupView, error) {
	app, err := s.deps.Apps.GetApplication(ctx, applicationID)
	if err != nil {
		return SetupView{}, err
	}
	view := SetupView{Application: app, RouteSharedWith: []string{}}
	if app.DefaultRouteID == nil {
		return view, nil
	}
	route, err := s.deps.Catalog.GetRoute(ctx, *app.DefaultRouteID)
	if err != nil {
		return SetupView{}, err
	}
	view.Route = &route
	users, err := s.deps.Apps.DefaultRouteUsers(ctx)
	if err != nil {
		return SetupView{}, err
	}
	view.RouteSharedWith = others(users[route.ID], app.Name)
	primary, err := s.deps.Catalog.GetModel(ctx, route.PrimaryModelID)
	if err != nil {
		return SetupView{}, err
	}
	view.PrimaryModel = &primary
	if route.FallbackModelID != nil {
		fallback, err := s.deps.Catalog.GetModel(ctx, *route.FallbackModelID)
		if err != nil {
			return SetupView{}, err
		}
		view.FallbackModel = &fallback
	}
	provider, err := s.deps.Catalog.GetProvider(ctx, primary.ProviderID)
	if err != nil {
		return SetupView{}, err
	}
	view.Provider = &provider
	return view, nil
}
