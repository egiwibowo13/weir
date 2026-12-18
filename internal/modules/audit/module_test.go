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

type fakeRetention struct {
	days  int
	err   error
	reads int
}

func (f *fakeRetention) RetentionDays(context.Context) (int, error) {
	f.reads++
	return f.days, f.err
}

// The retention is read at every run, so a change applies without a restart.
func TestMaintainReadsRetentionEachRun(t *testing.T) {
	m := New(Deps{DB: migrated(t), RetentionDays: 0})
	source := &fakeRetention{days: 30}
	m.UseRetention(source)
	for i, days := range []int{30, 90, 0} {
		source.days = days
		if err := m.Maintain(context.Background()); err != nil {
			t.Fatal(err)
		}
		if source.reads != i+1 {
			t.Errorf("run %d read the retention %d times", i+1, source.reads)
		}
	}
	// An unreadable value does not stop the run.
	source.err = context.DeadlineExceeded
	if err := m.Maintain(context.Background()); err != nil {
		t.Fatal(err)
	}
}
