package httpx

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
)

const sensitive = "SENSITIVE-sample"

func TestMiddleware(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	r := chi.NewRouter()
	r.Use(RequestID, Log(logger), Recover(logger, apierror.WriteAdmin), Timeout(time.Second))
	r.Post("/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Deadline(); !ok {
			t.Error("no deadline")
		}
		w.WriteHeader(http.StatusCreated)
	})
	r.Get("/panic", func(http.ResponseWriter, *http.Request) { panic("boom " + sensitive) })
	r.Get("/half", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("partial"))
		panic("boom")
	})

	serve := func(method, target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(sensitive))
		req.Header.Set("Authorization", "Bearer "+sensitive)
		req.Header.Set(RequestIDHeader, sensitive)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := serve(http.MethodPost, "/items/"+sensitive+"?q="+sensitive)
	if rec.Code != http.StatusCreated || len(rec.Header().Get(RequestIDHeader)) != 26 {
		t.Errorf("code %d, id %q", rec.Code, rec.Header().Get(RequestIDHeader))
	}
	rec = serve(http.MethodGet, "/panic")
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"internal_error"`) {
		t.Errorf("panic: %d %s", rec.Code, rec.Body)
	}
	serve(sensitive, "/nothing/"+sensitive)

	func() {
		defer func() {
			if v := recover(); v != http.ErrAbortHandler {
				t.Errorf("recovered %v", v)
			}
		}()
		serve(http.MethodGet, "/half")
	}()

	out := logs.String()
	for _, want := range []string{`"route":"/items/{id}"`, `"status":201`, `"status":500`, `"panic_type":"string"`, `"method":"OTHER"`} {
		if !strings.Contains(out, want) {
			t.Errorf("log misses %s", want)
		}
	}
	if strings.Contains(out, sensitive) {
		t.Error("log contains request content")
	}
}

func TestErrorFormats(t *testing.T) {
	e := &apierror.Error{Status: 403, Code: "blocked_by_policy", Type: "weir_policy", Message: "Blocked", Fields: map[string]string{"a": "b"}}
	for _, tt := range []struct {
		write func(http.ResponseWriter, *apierror.Error)
		want  string
	}{
		{apierror.WriteOpenAI, `{"error":{"code":"blocked_by_policy","message":"Blocked","param":null,"type":"weir_policy"}}`},
		{apierror.WriteAdmin, `{"error":{"code":"blocked_by_policy","fields":{"a":"b"},"message":"Blocked"}}`},
	} {
		rec := httptest.NewRecorder()
		tt.write(rec, e)
		if rec.Code != 403 || strings.TrimSpace(rec.Body.String()) != tt.want {
			t.Errorf("got %d %s", rec.Code, rec.Body)
		}
	}
}
