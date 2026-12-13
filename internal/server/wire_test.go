package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/weirhq/weir/internal/platform/clock"
)

func TestAdminHandlerWires(t *testing.T) {
	h := NewAdminHandler(Deps{Clock: clock.System{}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/v1/nothing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}
