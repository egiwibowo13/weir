package policy

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

func (s *service) routes(r chi.Router) {
	r.Get("/policy-sets/default", s.handleGet)
	r.Get("/policy-sets/default/versions", s.handleVersions)
	r.Get("/policy-sets/default/versions/{v}", s.handleVersion)
	r.Post("/policy-sets/default/publish", s.handlePublish)
	r.Post("/policy-sets/default/rollback", s.handleRollback)
	r.Put("/policy-sets/default/draft", s.handleSaveDraft)
	r.Post("/policy-sets/default/draft/validate", s.handleValidate)
	r.Post("/policy-sets/default/draft/impact", s.handleImpact)
	r.Post("/simulate", s.handleSimulate)
}

func (s *service) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid invalidError
	out := &apierror.Error{}
	switch {
	case errors.As(err, &invalid):
		out.Status, out.Code, out.Message, out.Fields = http.StatusBadRequest, "validation_failed", "Check the fields", invalid
	case errors.Is(err, errManagedByFile):
		out.Status, out.Code, out.Message = http.StatusConflict, "managed_by_file", "This policy set is set in weir.yaml"
	case errors.Is(err, errNoDraft):
		out.Status, out.Code, out.Message = http.StatusConflict, "no_draft", "Save a draft first"
	case errors.Is(err, errNoVersion):
		out.Status, out.Code, out.Message = http.StatusNotFound, "not_found", "Version not found"
	case errors.Is(err, errVersionConflict):
		out.Status, out.Code, out.Message = http.StatusConflict, "version_conflict", "The policy changed. Reload and try again"
	case errors.Is(err, errNoApplication):
		out.Status, out.Code, out.Message = http.StatusBadRequest, "validation_failed", "Check the fields"
		out.Fields = map[string]string{"application_id": "Choose an application"}
	default:
		s.deps.Logger.ErrorContext(r.Context(), "admin request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		out.Status, out.Code, out.Message = http.StatusInternalServerError, "internal_error", "Internal error"
	}
	apierror.WriteAdmin(w, out)
}

func (s *service) handleGet(w http.ResponseWriter, r *http.Request) {
	view, err := s.getSet(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

func (s *service) handleSaveDraft(w http.ResponseWriter, r *http.Request) {
	var body draftBody
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	view, err := s.saveDraft(r.Context(), body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

func (s *service) handleValidate(w http.ResponseWriter, r *http.Request) {
	var body draftBody
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	view, err := s.validateText(r.Context(), body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

func (s *service) handleImpact(w http.ResponseWriter, r *http.Request) {
	view, err := s.impact(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

func (s *service) handleSimulate(w http.ResponseWriter, r *http.Request) {
	var body simulateBody
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	view, err := s.simulate(r.Context(), body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// The answer holds the sample text in its tokenized form.
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, view)
}

func (s *service) handleVersions(w http.ResponseWriter, r *http.Request) {
	list, err := s.listVersions(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": list, "next_cursor": nil})
}

func (s *service) handleVersion(w http.ResponseWriter, r *http.Request) {
	number, err := strconv.Atoi(chi.URLParam(r, "v"))
	if err != nil || number < 1 {
		s.fail(w, r, errNoVersion)
		return
	}
	view, err := s.getVersion(r.Context(), number)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

func (s *service) handlePublish(w http.ResponseWriter, r *http.Request) {
	var body publishBody
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	view, err := s.publishDraft(r.Context(), body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

func (s *service) handleRollback(w http.ResponseWriter, r *http.Request) {
	var body rollbackBody
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	view, err := s.rollback(r.Context(), body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}
