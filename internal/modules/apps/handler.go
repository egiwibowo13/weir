package apps

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// pathID reads the {id} path parameter. A malformed ID is simply not found.
func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Message: "Not found"})
		return uuid.Nil, false
	}
	return id, true
}

func (s *service) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid validationError
	out := &apierror.Error{}
	switch {
	case errors.As(err, &invalid):
		out.Status, out.Code, out.Message, out.Fields = http.StatusBadRequest, "validation_failed", "Check the fields", invalid
	case errors.Is(err, errNotFound):
		out.Status, out.Code, out.Message = http.StatusNotFound, "not_found", "Not found"
	case errors.Is(err, errNameTaken):
		out.Status, out.Code, out.Message = http.StatusConflict, "name_taken", "An application with this name already exists"
	default:
		s.deps.Logger.ErrorContext(r.Context(), "admin request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		out.Status, out.Code, out.Message = http.StatusInternalServerError, "internal_error", "Internal error"
	}
	apierror.WriteAdmin(w, out)
}

func (s *service) handleListApplications(w http.ResponseWriter, r *http.Request) {
	page, apiErr := httpx.ParsePage(r)
	if apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	apps, err := s.listApplications(r.Context(), page)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPage(apps, page.Limit, func(a Application) uuid.UUID { return a.ID }))
}

func (s *service) handleCreateApplication(w http.ResponseWriter, r *http.Request) {
	var body newApplication
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	app, err := s.createApplication(r.Context(), body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, app)
}

func (s *service) handleGetApplication(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	app, err := s.getApplication(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, app)
}

func (s *service) handleUpdateApplication(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body applicationPatch
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	app, err := s.updateApplication(r.Context(), id, body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, app)
}

func (s *service) handleDeleteApplication(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.deleteApplication(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *service) handleListKeys(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	page, apiErr := httpx.ParsePage(r)
	if apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	keys, err := s.listKeys(r.Context(), id, page)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPage(keys, page.Limit, func(k APIKey) uuid.UUID { return k.ID }))
}

func (s *service) handleCreateKey(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body newKey
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	key, err := s.createKey(r.Context(), id, body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusCreated, key)
}

func (s *service) handleRevokeKey(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	key, err := s.revokeKey(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, key)
}
