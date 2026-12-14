package audit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func serve(m *Module) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	m.Routes(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/events/verify", nil))
	return rec
}

func TestVerifyEndpoint(t *testing.T) {
	m := New(Deps{DB: migrated(t)})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.Run(ctx)
	}()
	m.Writer().Write(admin(1))
	cancel()
	<-done
	m.Flush(context.Background()) // nothing left

	rec := serve(m)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"ok":true,"checked":1,"first_bad_seq":null}` {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestWithoutDatabase(t *testing.T) {
	m := New(Deps{})
	if rec := serve(m); rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "internal_error") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if err := m.Maintain(context.Background()); err == nil {
		t.Error("maintenance without a database")
	}
	m.Writer().Write(admin(1))
	m.Flush(context.Background()) // fails, and does not hang
	if len(m.writer.queue) != 0 {
		t.Error("still queued")
	}
}
