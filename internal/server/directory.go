package server

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/identity"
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

	out.Models, out.Providers, err = d.catalog.Names(ctx, refs.Models, refs.Providers)
	failed = append(failed, err)
	return out, errors.Join(failed...)
}
