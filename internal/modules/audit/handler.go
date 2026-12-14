package audit

import (
	"log/slog"
	"net/http"

	"github.com/weirhq/weir/internal/platform/apierror"
	"github.com/weirhq/weir/internal/platform/httpx"
)

func (m *Module) verifyEvents(w http.ResponseWriter, r *http.Request) {
	result, err := m.svc.Verify(r.Context())
	if err != nil {
		m.logger.ErrorContext(r.Context(), "audit chain could not be verified",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "Internal error"})
		return
	}
	httpx.JSON(w, http.StatusOK, result)
}
