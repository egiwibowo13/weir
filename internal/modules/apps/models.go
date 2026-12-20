package apps

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/egiwibowo13/weir/internal/modules/apps/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// applicationModels is what the admin API says about the models of an
// application.
type applicationModels struct {
	ModelIDs []uuid.UUID `json:"model_ids"`
}

func (s *service) listModelIDs(ctx context.Context, applicationID uuid.UUID) (applicationModels, error) {
	if _, err := s.queries().GetApplication(ctx, applicationID); err != nil {
		return applicationModels{}, dbError(err)
	}
	ids, err := s.queries().ListApplicationModelIDs(ctx, applicationID)
	if err != nil {
		return applicationModels{}, err
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return applicationModels{ModelIDs: ids}, nil
}

// changeModels adds or removes a model of an application. Keys are dropped
// from the cache, so the next request sees the change.
func (s *service) changeModels(ctx context.Context, applicationID, modelID uuid.UUID, add bool) error {
	q := s.queries()
	if _, err := q.GetApplication(ctx, applicationID); err != nil {
		return dbError(err)
	}
	if add {
		err := q.AddApplicationModel(ctx, dbgen.AddApplicationModelParams{ApplicationID: applicationID, ModelID: modelID})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
			return validationError{"model_id": "Unknown model"}
		}
		if err != nil {
			return err
		}
	} else if err := q.RemoveApplicationModel(ctx, dbgen.RemoveApplicationModelParams{ApplicationID: applicationID, ModelID: modelID}); err != nil {
		return err
	}
	keyIDs, err := q.ListKeyIDs(ctx, applicationID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	s.invalidate(ctx, keyIDs...)
	action := "application_model_removed"
	if add {
		action = "application_model_added"
	}
	s.record(ctx, action, "application", applicationID)
	return nil
}

func (s *service) handleListModels(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	out, err := s.listModelIDs(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *service) handleAddModel(w http.ResponseWriter, r *http.Request) {
	s.handleChangeModel(w, r, true)
}
func (s *service) handleRemoveModel(w http.ResponseWriter, r *http.Request) {
	s.handleChangeModel(w, r, false)
}

func (s *service) handleChangeModel(w http.ResponseWriter, r *http.Request, add bool) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	modelID, err := uuid.Parse(chi.URLParam(r, "modelId"))
	if err != nil {
		apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Message: "Not found"})
		return
	}
	if err := s.changeModels(r.Context(), id, modelID, add); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
