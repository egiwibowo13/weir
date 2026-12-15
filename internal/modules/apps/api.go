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
}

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
	AppRPMLimit    *int32
	AppTPMLimit    *int32
	KeyRPMLimit    *int32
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
