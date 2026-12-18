package reporting

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

func (m *Module) overview(w http.ResponseWriter, r *http.Request) {
	rangeName := r.URL.Query().Get("range")
	if rangeName == "" {
		rangeName = "24h"
	}
	result, err := m.Service().Overview(r.Context(), rangeName)
	switch {
	case errors.Is(err, ErrUnknownRange):
		apierror.WriteAdmin(w, &apierror.Error{
			Status: http.StatusBadRequest, Code: "validation_failed", Message: "Check the highlighted fields",
			Fields: map[string]string{"range": "Must be 24h, 7d or 30d"},
		})
	case err != nil:
		m.deps.Logger.ErrorContext(r.Context(), "overview could not be read",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "Internal error"})
	default:
		httpx.JSON(w, http.StatusOK, result)
	}
}
