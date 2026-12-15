// Package identity manages admins, sessions and invites.
package identity

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
)

// Service is the only surface other modules may use.
type Service interface {
	// RequireAdmin rejects requests without a valid session, and requests that
	// change state without the CSRF token.
	RequireAdmin(next http.Handler) http.Handler
	// StartSetup returns a new setup token when no admin exists yet. Only its
	// hash is kept, in memory.
	StartSetup(ctx context.Context) (token string, needed bool, err error)
	// CreateAdmin adds an admin. The first one becomes the owner.
	CreateAdmin(ctx context.Context, admin NewAdmin) (Admin, error)
	// ResetPassword changes a password and signs the admin out everywhere.
	ResetPassword(ctx context.Context, email, password string) error
	// Names returns the names of admins. Unknown IDs are left out.
	Names(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// Admin is a signed in administrator.
type Admin struct {
	ID      uuid.UUID `json:"id"`
	Email   string    `json:"email"`
	Name    string    `json:"name"`
	IsOwner bool      `json:"is_owner"`
}

// NewAdmin holds the data of an admin to create.
type NewAdmin struct {
	Email    string
	Name     string
	Password string
}

// Errors returned by Service.
var (
	ErrEmailTaken = errors.New("identity: an admin with this email already exists")
	ErrNotFound   = errors.New("identity: no admin with this email")
)

// ValidationError lists the invalid fields. It never holds their values.
type ValidationError map[string]string

// Error implements error.
func (e ValidationError) Error() string {
	msg := "identity: invalid"
	for _, field := range []string{"email", "name", "password"} {
		if problem, ok := e[field]; ok {
			msg += " " + field + " (" + problem + ")"
		}
	}
	return msg
}

type sessionKey struct{}

// AdminFrom returns the admin of a request that passed RequireAdmin.
func AdminFrom(ctx context.Context) (Admin, bool) {
	s, ok := ctx.Value(sessionKey{}).(session)
	return s.admin, ok
}
