package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egiwibowo13/weir/internal/platform/clock"
)

func TestAdminHandlerWires(t *testing.T) {
	h := Wire(Deps{Clock: clock.System{}}).Admin
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/v1/nothing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}
