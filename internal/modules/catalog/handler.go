package catalog

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

func (s *service) fail(w http.ResponseWriter, r *http.Request, err error) {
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
	case errors.Is(err, errManaged):
		out.Status, out.Code, out.Message = http.StatusConflict, "managed_by_file", "Set in weir.yaml. Change the file to edit it"
	default:
		s.deps.Logger.ErrorContext(r.Context(), "admin request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		out.Status, out.Code, out.Message = http.StatusInternalServerError, "internal_error", "Internal error"
	}
	apierror.WriteAdmin(w, out)
}

// pathID reads the {id} path parameter. A malformed ID is simply not found.
func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Message: "Not found"})
		return uuid.Nil, false
	}
	return id, true
}

func list[T any](s *service, load func(context.Context, httpx.PageRequest) ([]T, error), id func(T) uuid.UUID) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, apiErr := httpx.ParsePage(r)
		if apiErr != nil {
			apierror.WriteAdmin(w, apiErr)
			return
		}
		rows, err := load(r.Context(), page)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, httpx.NewPage(rows, page.Limit, id))
	}
}

func create[In, Out any](s *service, save func(context.Context, In) (Out, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body In
		if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
			apierror.WriteAdmin(w, apiErr)
			return
		}
		out, err := save(r.Context(), body)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusCreated, out)
	}
}

func update[In, Out any](s *service, save func(context.Context, uuid.UUID, In) (Out, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var body In
		if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
			apierror.WriteAdmin(w, apiErr)
			return
		}
		out, err := save(r.Context(), id, body)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, out)
	}
}

func remove(s *service, drop func(context.Context, uuid.UUID) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := drop(r.Context(), id); err != nil {
			s.fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *service) handleTestProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	result, err := s.testProvider(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, result)
}

func (s *service) routes(r chi.Router) {
	r.Get("/providers", list(s, s.listProviders, func(p providerView) uuid.UUID { return p.ID }))
	r.Post("/providers", create(s, s.createProvider))
	r.Patch("/providers/{id}", update(s, s.updateProvider))
	r.Delete("/providers/{id}", remove(s, s.deleteProvider))
	r.Post("/providers/{id}/test", s.handleTestProvider)
	r.Get("/models", list(s, s.listModels, func(m modelView) uuid.UUID { return m.ID }))
	r.Post("/models", create(s, s.createModel))
	r.Patch("/models/{id}", update(s, s.updateModel))
	r.Delete("/models/{id}", remove(s, s.deleteModel))
	r.Get("/routes", list(s, s.listRoutes, func(v routeView) uuid.UUID { return v.ID }))
	r.Post("/routes", create(s, s.createRoute))
	r.Patch("/routes/{id}", update(s, s.updateRoute))
	r.Delete("/routes/{id}", remove(s, s.deleteRoute))
}
