package connect

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

const (
	defaultMode     = "balanced"
	defaultClass    = "internal"
	maxSlugChars    = 100
	suffixRoom      = 6 // room for "-99" style suffixes
	maxNameTries    = 50
	rollbackTimeout = 10 * time.Second
	maxModelChars   = 200
	maxAppChars     = 100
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

func nameTaken(message string) *apierror.Error {
	return &apierror.Error{Status: http.StatusConflict, Code: "name_taken", Message: message}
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

// freeName calls create with base, then base-2, base-3 and so on, while the
// name is taken.
func freeName(base string, create func(name string) error) error {
	for i := 1; i <= maxNameTries; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		err := create(name)
		var apiErr *apierror.Error
		if errors.As(err, &apiErr) && apiErr.Code == "name_taken" {
			continue
		}
		return err
	}
	return nameTaken("No free name was found")
}

// base is the start of the names that belong to an application.
func base(application string) string {
	return slugOf(application, "app", maxSlugChars-suffixRoom)
}

func validMode(mode string) bool {
	return mode == "monitor" || mode == "balanced" || mode == "strict"
}

func (s *service) Connect(ctx context.Context, in Request) (out Connection, err error) {
	in.ApplicationName = strings.TrimSpace(in.ApplicationName)
	in.Model = strings.TrimSpace(in.Model)
	in.ProviderKind = strings.TrimSpace(in.ProviderKind)
	if in.Mode == "" {
		in.Mode = defaultMode
	}
	fields := map[string]string{}
	if n := utf8.RuneCountInString(in.ApplicationName); n == 0 || n > maxAppChars {
		fields["application_name"] = "Required, at most 100 characters"
	}
	if in.ProviderKind == "" {
		fields["provider_kind"] = "Choose a provider"
	}
	if n := utf8.RuneCountInString(in.Model); n == 0 || n > maxModelChars {
		fields["model"] = "Required, at most 200 characters"
	}
	if !validMode(in.Mode) {
		fields["mode"] = "Choose monitor, balanced or strict"
	}
	if len(fields) > 0 {
		return Connection{}, invalid(fields)
	}
	// Check the name first, so that a taken name leaves nothing behind, not even
	// an audit event.
	taken, err := s.deps.Apps.NameTaken(ctx, in.ApplicationName)
	if err != nil {
		return Connection{}, err
	}
	if taken {
		return Connection{}, nameTaken("An application with this name already exists")
	}

	var rollback undo
	defer func() {
		if err != nil {
			rollback.run(ctx, s.deps.Logger)
		}
	}()

	app := base(in.ApplicationName)
	provider, err := s.newProvider(ctx, app, in, &rollback)
	if err != nil {
		return Connection{}, err
	}
	model, err := s.newModel(ctx, app, catalog.NewModel{
		ProviderID: provider.ID, ProviderModel: in.Model, DisplayName: in.Model, MaxClass: defaultClass,
	}, &rollback)
	if err != nil {
		return Connection{}, err
	}
	route, err := s.newRoute(ctx, app, model.ID, nil, nil, nil, &rollback)
	if err != nil {
		return Connection{}, err
	}
	created, err := s.deps.Apps.CreateApplication(ctx, apps.NewApplication{
		Name: in.ApplicationName, Mode: in.Mode, DefaultRouteID: &route.ID,
	})
	if err != nil {
		return Connection{}, fmt.Errorf("connect: create application: %w", err)
	}
	rollback.add(func(ctx context.Context) error { return s.deps.Apps.DeleteApplication(ctx, created.ID) })
	key, err := s.deps.Apps.CreateKey(ctx, created.ID, apps.NewKey{Name: "default", Kind: "live"})
	if err != nil {
		return Connection{}, fmt.Errorf("connect: create key: %w", err)
	}
	created.KeyCount = 1
	return Connection{Application: created, Provider: provider, Model: model, Route: route, Key: key}, nil
}

// newProvider creates the provider of an application. The data policy comes
// from another provider of the same kind when there is one, else from the
// defaults of the catalog. It is never marked as verified.
func (s *service) newProvider(ctx context.Context, app string, in Request, rollback *undo) (catalog.Provider, error) {
	var posture *catalog.PostureInput
	switch other, err := s.deps.Catalog.FindProviderByKind(ctx, in.ProviderKind); {
	case err == nil:
		p := other.Posture
		posture = &catalog.PostureInput{
			Location: &p.Location, ZeroRetention: &p.ZeroRetention, TrainingUse: &p.TrainingUse,
			SourceURL: httpx.Optional[string]{Set: true, Value: p.SourceURL},
		}
	case !errors.Is(err, catalog.ErrNotFound):
		return catalog.Provider{}, err
	}
	var provider catalog.Provider
	err := freeName(slugOf(app+"-"+in.ProviderKind, "provider", maxSlugChars-suffixRoom), func(slug string) (err error) {
		provider, err = s.deps.Catalog.CreateProvider(ctx, catalog.NewProvider{
			Slug: slug, Kind: in.ProviderKind, BaseURL: in.BaseURL, APIKey: in.APIKey, Posture: posture,
		})
		return err
	})
	if err != nil {
		return catalog.Provider{}, err
	}
	rollback.add(func(ctx context.Context) error { return s.deps.Catalog.DeleteProvider(ctx, provider.ID) })
	return provider, nil
}

// newModel creates a model whose ID holds the application name, so that models
// of two applications never share an ID. in.Slug is set here.
func (s *service) newModel(ctx context.Context, app string, in catalog.NewModel, rollback *undo) (catalog.Model, error) {
	var model catalog.Model
	err := freeName(slugOf(app+"-"+in.ProviderModel, "model", maxSlugChars-suffixRoom), func(slug string) (err error) {
		in.Slug = slug
		model, err = s.deps.Catalog.CreateModel(ctx, in)
		return err
	})
	if err != nil {
		return catalog.Model{}, err
	}
	rollback.add(func(ctx context.Context) error { return s.deps.Catalog.DeleteModel(ctx, model.ID) })
	return model, nil
}

// newRoute creates a route named after the application. A name that is taken
// gets the suffix -2, -3 and so on.
func (s *service) newRoute(ctx context.Context, app string, primary uuid.UUID, fallback *uuid.UUID,
	timeoutMS, retries *int32, rollback *undo,
) (catalog.Route, error) {
	var route catalog.Route
	err := freeName(app, func(name string) (err error) {
		route, err = s.deps.Catalog.CreateRoute(ctx, catalog.NewRoute{
			Name: name, PrimaryModelID: primary, FallbackModelID: fallback, TimeoutMS: timeoutMS, MaxRetries: retries,
		})
		return err
	})
	if err != nil {
		return catalog.Route{}, err
	}
	rollback.add(func(ctx context.Context) error { return s.deps.Catalog.DeleteRoute(ctx, route.ID) })
	return route, nil
}

// chain is what an application uses, read from its default route.
type chain struct {
	app      apps.Application
	route    catalog.Route
	primary  catalog.Model
	fallback *catalog.Model
	provider catalog.Provider // the provider of the primary model
}

// models lists the models of the chain, primary first.
func (c chain) models() []catalog.Model {
	out := []catalog.Model{c.primary}
	if c.fallback != nil {
		out = append(out, *c.fallback)
	}
	return out
}

func (s *service) chainOf(ctx context.Context, applicationID uuid.UUID) (chain, error) {
	app, err := s.deps.Apps.GetApplication(ctx, applicationID)
	if err != nil {
		return chain{}, err
	}
	c := chain{app: app}
	if app.DefaultRouteID == nil {
		return c, errNoRoute
	}
	if c.route, err = s.deps.Catalog.GetRoute(ctx, *app.DefaultRouteID); err != nil {
		return chain{}, err
	}
	if c.primary, err = s.deps.Catalog.GetModel(ctx, c.route.PrimaryModelID); err != nil {
		return chain{}, err
	}
	if c.route.FallbackModelID != nil {
		fallback, err := s.deps.Catalog.GetModel(ctx, *c.route.FallbackModelID)
		if err != nil {
			return chain{}, err
		}
		c.fallback = &fallback
	}
	if c.provider, err = s.deps.Catalog.GetProvider(ctx, c.primary.ProviderID); err != nil {
		return chain{}, err
	}
	return c, nil
}

var errNoRoute = &apierror.Error{Status: http.StatusConflict, Code: "no_route", Message: "This application has no route"}

// sharing names the other applications that use the route, a model or a
// provider of the chain.
type sharing struct {
	route, models, providers []string
}

func (s *service) sharing(ctx context.Context, c chain) (sharing, error) {
	users, err := s.deps.Apps.DefaultRouteUsers(ctx)
	if err != nil {
		return sharing{}, err
	}
	chains, err := s.deps.Catalog.RouteChains(ctx)
	if err != nil {
		return sharing{}, err
	}
	ownModels, ownProviders := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, m := range c.models() {
		ownModels[m.ID], ownProviders[m.ProviderID] = true, true
	}
	route := others(users[c.route.ID], c.app.Name)
	models, providers := map[string]bool{}, map[string]bool{}
	// Applications on the same route use all of it.
	for _, name := range route {
		models[name], providers[name] = true, true
	}
	for routeID, names := range users {
		other, ok := chains[routeID]
		if !ok || routeID == c.route.ID {
			continue
		}
		usesModel := ownModels[other.PrimaryModelID] || (other.FallbackModelID != nil && ownModels[*other.FallbackModelID])
		usesProvider := ownProviders[other.PrimaryProviderID] ||
			(other.FallbackProviderID != nil && ownProviders[*other.FallbackProviderID])
		for _, name := range others(names, c.app.Name) {
			models[name] = models[name] || usesModel
			providers[name] = providers[name] || usesProvider
		}
	}
	return sharing{route: route, models: keys(models), providers: keys(providers)}, nil
}

// keys lists the names set to true, sorted.
func keys(set map[string]bool) []string {
	out := []string{}
	for name, on := range set {
		if on {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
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

func (s *service) OwnRoute(ctx context.Context, applicationID uuid.UUID) (route catalog.Route, err error) {
	c, err := s.chainOf(ctx, applicationID)
	if err != nil {
		return catalog.Route{}, err
	}
	users, err := s.deps.Apps.DefaultRouteUsers(ctx)
	if err != nil {
		return catalog.Route{}, err
	}
	if len(others(users[c.route.ID], c.app.Name)) == 0 {
		return c.route, nil
	}
	var rollback undo
	defer func() {
		if err != nil {
			rollback.run(ctx, s.deps.Logger)
		}
	}()
	route, err = s.newRoute(ctx, base(c.app.Name), c.route.PrimaryModelID, c.route.FallbackModelID,
		&c.route.TimeoutMS, &c.route.MaxRetries, &rollback)
	if err != nil {
		return catalog.Route{}, err
	}
	if _, err = s.deps.Apps.SetDefaultRoute(ctx, c.app.ID, route.ID); err != nil {
		return catalog.Route{}, fmt.Errorf("connect: set route: %w", err)
	}
	return route, nil
}

func (s *service) OwnProvider(ctx context.Context, applicationID uuid.UUID) (out OwnedChain, err error) {
	c, err := s.chainOf(ctx, applicationID)
	if err != nil {
		return OwnedChain{}, err
	}
	shared, err := s.sharing(ctx, c)
	if err != nil {
		return OwnedChain{}, err
	}
	if len(shared.route) == 0 && len(shared.models) == 0 && len(shared.providers) == 0 {
		return OwnedChain{Provider: c.provider, Model: c.primary, Route: c.route}, nil
	}
	var rollback undo
	defer func() {
		if err != nil {
			rollback.run(ctx, s.deps.Logger)
		}
	}()
	app := base(c.app.Name)
	providers := map[uuid.UUID]catalog.Provider{}
	copyModel := func(m catalog.Model) (catalog.Model, error) {
		provider, ok := providers[m.ProviderID]
		if !ok {
			source, err := s.deps.Catalog.GetProvider(ctx, m.ProviderID)
			if err != nil {
				return catalog.Model{}, err
			}
			err = freeName(slugOf(app+"-"+source.Kind, "provider", maxSlugChars-suffixRoom), func(slug string) (err error) {
				provider, err = s.deps.Catalog.CopyProvider(ctx, m.ProviderID, slug)
				return err
			})
			if err != nil {
				return catalog.Model{}, err
			}
			rollback.add(func(ctx context.Context) error { return s.deps.Catalog.DeleteProvider(ctx, provider.ID) })
			providers[m.ProviderID] = provider
		}
		return s.newModel(ctx, app, catalog.NewModel{
			ProviderID: provider.ID, ProviderModel: m.ProviderModel, DisplayName: m.DisplayName, MaxClass: m.MaxClass,
			PriceInPerMTok: m.PriceInPerMTok, PriceOutPerMTok: m.PriceOutPerMTok,
		}, &rollback)
	}
	primary, err := copyModel(c.primary)
	if err != nil {
		return OwnedChain{}, err
	}
	var fallbackID *uuid.UUID
	if c.fallback != nil {
		fallback, err := copyModel(*c.fallback)
		if err != nil {
			return OwnedChain{}, err
		}
		fallbackID = &fallback.ID
	}
	route, err := s.newRoute(ctx, app, primary.ID, fallbackID, &c.route.TimeoutMS, &c.route.MaxRetries, &rollback)
	if err != nil {
		return OwnedChain{}, err
	}
	if _, err = s.deps.Apps.SetDefaultRoute(ctx, c.app.ID, route.ID); err != nil {
		return OwnedChain{}, fmt.Errorf("connect: set route: %w", err)
	}
	return OwnedChain{Provider: providers[c.primary.ProviderID], Model: primary, Route: route}, nil
}

func (s *service) Setup(ctx context.Context, applicationID uuid.UUID) (SetupView, error) {
	c, err := s.chainOf(ctx, applicationID)
	if errors.Is(err, errNoRoute) {
		return SetupView{
			Application: c.app, RouteSharedWith: []string{}, ModelSharedWith: []string{}, ProviderSharedWith: []string{},
		}, nil
	}
	if err != nil {
		return SetupView{}, err
	}
	shared, err := s.sharing(ctx, c)
	if err != nil {
		return SetupView{}, err
	}
	return SetupView{
		Application: c.app, Route: &c.route, PrimaryModel: &c.primary, FallbackModel: c.fallback, Provider: &c.provider,
		RouteSharedWith: shared.route, ModelSharedWith: shared.models, ProviderSharedWith: shared.providers,
	}, nil
}

// ApplicationDeleted removes the route, models and providers of a deleted
// application, unless another application still uses them, they are set in
// weir.yaml, or history refers to them. Nothing here fails the deletion.
func (s *service) ApplicationDeleted(ctx context.Context, app apps.Application) {
	if app.DefaultRouteID == nil {
		return
	}
	failed := 0
	route, err := s.deps.Catalog.GetRoute(ctx, *app.DefaultRouteID)
	if err != nil || route.ManagedByFile || len(route.UsedBy) > 0 {
		return
	}
	if err := s.deps.Catalog.DeleteRoute(ctx, route.ID); err != nil {
		s.deps.Logger.WarnContext(ctx, "connect cleanup kept route")
		return
	}
	modelIDs := []uuid.UUID{route.PrimaryModelID}
	if route.FallbackModelID != nil {
		modelIDs = append(modelIDs, *route.FallbackModelID)
	}
	var providerIDs []uuid.UUID
	for _, id := range modelIDs {
		model, err := s.deps.Catalog.GetModel(ctx, id)
		if err != nil {
			continue
		}
		if !slices.Contains(providerIDs, model.ProviderID) {
			providerIDs = append(providerIDs, model.ProviderID)
		}
		// A model that another route or the usage history refers to stays.
		if model.ManagedByFile || s.deps.Catalog.DeleteModel(ctx, id) != nil {
			failed++
		}
	}
	for _, id := range providerIDs {
		provider, err := s.deps.Catalog.GetProvider(ctx, id)
		if err != nil {
			continue
		}
		if provider.ManagedByFile || s.deps.Catalog.DeleteProvider(ctx, id) != nil {
			failed++
		}
	}
	if failed > 0 {
		s.deps.Logger.InfoContext(ctx, "connect cleanup kept entities", slog.Int("kept", failed))
	}
}
