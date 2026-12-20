package connect

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// fail writes an error. The messages never hold a model name, key or
// credential.
func (s *service) fail(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *apierror.Error
	switch {
	case errors.As(err, &apiErr):
	case errors.Is(err, apps.ErrApplicationNotFound), errors.Is(err, catalog.ErrNotFound):
		apiErr = &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Message: "Not found"}
	default:
		s.deps.Logger.ErrorContext(r.Context(), "admin request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		apiErr = &apierror.Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "Internal error"}
	}
	apierror.WriteAdmin(w, apiErr)
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Message: "Not found"})
		return uuid.Nil, false
	}
	return id, true
}

func (s *service) handleConnect(w http.ResponseWriter, r *http.Request) {
	var body Request
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	out, err := s.Connect(r.Context(), body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// The response holds the key.
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusCreated, out)
}

func (s *service) handleOwnRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	out, err := s.OwnRoute(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *service) handleOwnProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	out, err := s.OwnProvider(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *service) handleSetup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	out, err := s.Setup(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}
