// Package apps manages applications and API keys.
package apps

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
)

// Service is the only surface other modules may use.
type Service interface {
	// Authenticate guards data plane routes with an API key.
	Authenticate(next http.Handler) http.Handler
	// Verify returns who a key belongs to, or ErrInvalidKey.
	Verify(ctx context.Context, key string) (Principal, error)
	// Listen drops cached keys when another instance changes them. It blocks
	// until ctx ends.
	Listen(ctx context.Context)
	// Names returns the names of applications and the labels of keys, deleted
	// and revoked ones included. Unknown IDs are left out.
	Names(ctx context.Context, applications, keys []uuid.UUID) (map[uuid.UUID]string, map[uuid.UUID]KeyLabel, error)
	// Summary returns what a policy test needs to know of an application, or
	// ErrApplicationNotFound.
	Summary(ctx context.Context, id uuid.UUID) (Summary, error)

	// The methods below manage applications for the connect module. They check
	// the values like the admin API does and record the same audit events.
	// Invalid values and a taken name come back as *apierror.Error. A missing
	// application is ErrApplicationNotFound.

	CreateApplication(ctx context.Context, in NewApplication) (Application, error)
	GetApplication(ctx context.Context, id uuid.UUID) (Application, error)
	// DeleteApplication hides the application and revokes its keys.
	DeleteApplication(ctx context.Context, id uuid.UUID) error
	// SetDefaultRoute points the application at a route.
	SetDefaultRoute(ctx context.Context, id, routeID uuid.UUID) (Application, error)
	// CreateKey makes a key. The result is the only place that holds the secret.
	CreateKey(ctx context.Context, applicationID uuid.UUID, in NewKey) (CreatedKey, error)
	// DefaultRouteUsers names the applications of each route.
	DefaultRouteUsers(ctx context.Context) (map[uuid.UUID][]string, error)
	// NameTaken says whether an application with this name exists.
	NameTaken(ctx context.Context, name string) (bool, error)
}

// Cleaner removes what belonged to an application. The connect module
// implements it.
type Cleaner interface {
	// ApplicationDeleted runs after the admin API deleted an application. It is
	// best effort: a failure does not undo the deletion.
	ApplicationDeleted(ctx context.Context, app Application)
}

// NewApplication holds the values of a new application.
type NewApplication = newApplication

// NewKey holds the values of a new API key.
type NewKey = newKey

// CreatedKey is a new key with its secret.
type CreatedKey = createdKey

// Summary is an application as a policy sees it.
type Summary struct {
	Name           string
	Mode           string
	DefaultRouteID *uuid.UUID
}

// ErrApplicationNotFound is returned for an application that does not exist or
// was deleted.
var ErrApplicationNotFound = errors.New("apps: application not found")

// KeyLabel is what may be shown of an API key.
type KeyLabel struct {
	Name  string
	Last4 string
}

// Projects provides the project that new applications belong to. The owner of
// projects implements it.
type Projects interface {
	DefaultProjectID(ctx context.Context) (uuid.UUID, error)
}

// Principal is the application behind a data plane request.
type Principal struct {
	ApplicationID  uuid.UUID
	ProjectID      uuid.UUID
	APIKeyID       uuid.UUID
	Application    string
	Mode           string
	DefaultRouteID *uuid.UUID
	// ModelIDs are the models the application was given. The models of its
	// default route may be used as well.
	ModelIDs    []uuid.UUID
	AppRPMLimit *int32
	AppTPMLimit *int32
	KeyRPMLimit *int32
	// TokenSecret keys the tokenization HMAC. Never log it.
	TokenSecret []byte
}

// ErrInvalidKey covers unknown, revoked and expired keys alike.
var ErrInvalidKey = errors.New("apps: invalid API key")

type principalKey struct{}

// PrincipalFrom returns the principal of a request that passed Authenticate.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
