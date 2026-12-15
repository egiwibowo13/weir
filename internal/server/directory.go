package server

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/weirhq/weir/internal/modules/apps"
	"github.com/weirhq/weir/internal/modules/audit"
	"github.com/weirhq/weir/internal/modules/catalog"
	"github.com/weirhq/weir/internal/modules/identity"
)

// directory names what audit events refer to, by asking the owning modules.
type directory struct {
	apps     apps.Service
	identity identity.Service
	catalog  catalog.Service
}

// Names implements audit.Directory.
func (d directory) Names(ctx context.Context, refs audit.Refs) (audit.Names, error) {
	var out audit.Names
	var failed []error

	applications, keys, err := d.apps.Names(ctx, refs.Applications, refs.APIKeys)
	failed = append(failed, err)
	out.Applications = applications
	out.APIKeys = make(map[uuid.UUID]string, len(keys))
	for id, key := range keys {
		out.APIKeys[id] = key.Name + ", ••••" + key.Last4
	}

	if len(refs.Admins) > 0 {
		out.Admins, err = d.identity.Names(ctx, refs.Admins)
		failed = append(failed, err)
	}

	out.Models, out.Providers, err = d.models(ctx, refs.Models)
	failed = append(failed, err)
	return out, errors.Join(failed...)
}

// models names models and their providers through the routes and model slugs
// that requests used, then through the other routes. A model that is disabled,
// or no longer reachable by any of them, stays unnamed.
func (d directory) models(ctx context.Context, refs []audit.ModelRef) (models, providers map[uuid.UUID]string, err error) {
	models, providers = map[uuid.UUID]string{}, map[uuid.UUID]string{}
	if len(refs) == 0 {
		return models, providers, nil
	}
	var failed []error
	tried := map[string]bool{}
	resolve := func(name string) {
		if name == "" || tried[name] {
			return
		}
		tried[name] = true
		target, err := d.catalog.Resolve(ctx, name)
		if err != nil {
			if !errors.Is(err, catalog.ErrRouteNotFound) {
				failed = append(failed, err)
			}
			return
		}
		for _, m := range []*catalog.ModelTarget{&target.Primary, target.Fallback} {
			if m != nil {
				models[m.ModelID], providers[m.ProviderID] = m.DisplayName, m.ProviderSlug
			}
		}
	}

	for _, ref := range refs {
		resolve(ref.RouteName)
	}
	for _, ref := range refs {
		if _, ok := models[ref.ModelID]; ok {
			continue
		}
		routes, err := d.catalog.RouteNames(ctx)
		if err != nil {
			failed = append(failed, err)
			break
		}
		for _, name := range routes {
			resolve(name)
		}
		break
	}
	return models, providers, errors.Join(failed...)
}
