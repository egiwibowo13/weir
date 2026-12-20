package apps

// The part of Service that other modules use to manage applications.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// clientError describes an error the client can fix, or returns nil for any
// other error.
func clientError(err error) *apierror.Error {
	var invalid validationError
	switch {
	case errors.As(err, &invalid):
		return &apierror.Error{Status: http.StatusBadRequest, Code: "validation_failed", Message: "Check the fields", Fields: invalid}
	case errors.Is(err, errNotFound):
		return &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Message: "Not found"}
	case errors.Is(err, errNameTaken):
		return &apierror.Error{Status: http.StatusConflict, Code: "name_taken", Message: "An application with this name already exists"}
	}
	return nil
}

// forOthers turns a missing application into ErrApplicationNotFound and client
// errors into *apierror.Error.
func forOthers(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errNotFound):
		return ErrApplicationNotFound
	}
	if out := clientError(err); out != nil {
		return out
	}
	return err
}

func (s *service) CreateApplication(ctx context.Context, in NewApplication) (Application, error) {
	out, err := s.createApplication(ctx, in)
	return out, forOthers(err)
}

func (s *service) GetApplication(ctx context.Context, id uuid.UUID) (Application, error) {
	out, err := s.getApplication(ctx, id)
	return out, forOthers(err)
}

func (s *service) DeleteApplication(ctx context.Context, id uuid.UUID) error {
	return forOthers(s.deleteApplication(ctx, id))
}

func (s *service) NameTaken(ctx context.Context, name string) (bool, error) {
	taken, err := s.queries().ApplicationNameExists(ctx, strings.TrimSpace(name))
	if err != nil {
		return false, fmt.Errorf("apps: check name: %w", err)
	}
	return taken, nil
}

func (s *service) SetDefaultRoute(ctx context.Context, id, routeID uuid.UUID) (Application, error) {
	out, err := s.updateApplication(ctx, id, applicationPatch{DefaultRouteID: httpx.Optional[uuid.UUID]{Set: true, Value: &routeID}})
	return out, forOthers(err)
}

func (s *service) CreateKey(ctx context.Context, applicationID uuid.UUID, in NewKey) (CreatedKey, error) {
	out, err := s.createKey(ctx, applicationID, in)
	return out, forOthers(err)
}
