package privacy

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

func (a *admin) routes(r chi.Router) {
	r.Get("/detectors", a.handleList)
	r.Post("/detectors/custom", a.handleCreate)
	r.Post("/detectors/custom/test", a.handleTest)
	r.Delete("/detectors/custom/{id}", a.handleDelete)
	r.Patch("/detectors/{detector_id}", a.handleUpdate)
}

func (a *admin) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid validationError
	var conflict conflictError
	out := &apierror.Error{}
	switch {
	case errors.As(err, &invalid):
		out.Status, out.Code, out.Message, out.Fields = http.StatusBadRequest, "validation_failed", "Check the fields", invalid
	case errors.As(err, &conflict):
		out.Status, out.Code, out.Message = http.StatusConflict, conflict.code, conflict.message
	case errors.Is(err, errNotFound):
		out.Status, out.Code, out.Message = http.StatusNotFound, "not_found", "Not found"
	default:
		a.logger.ErrorContext(r.Context(), "admin request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		out.Status, out.Code, out.Message = http.StatusInternalServerError, "internal_error", "Internal error"
	}
	apierror.WriteAdmin(w, out)
}

func (a *admin) handleList(w http.ResponseWriter, r *http.Request) {
	views, err := a.list(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": views})
}

func (a *admin) handleUpdate(w http.ResponseWriter, r *http.Request) {
	var body detectorPatch
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	view, err := a.update(r.Context(), chi.URLParam(r, "detector_id"), body)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

func (a *admin) handleCreate(w http.ResponseWriter, r *http.Request) {
	var body newCustom
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	view, err := a.create(r.Context(), body)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, view)
}

func (a *admin) handleTest(w http.ResponseWriter, r *http.Request) {
	var body testRequest
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	matches, err := a.test(r.Context(), body)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"matches": matches})
}

func (a *admin) handleDelete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil { // a malformed ID is simply not found
		a.fail(w, r, errNotFound)
		return
	}
	if err := a.remove(r.Context(), id); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
