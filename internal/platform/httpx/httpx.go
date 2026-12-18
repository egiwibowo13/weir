// Package httpx provides JSON helpers, pagination and common middleware.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
)

// RequestIDHeader carries the request ID on every response (plan 7.1).
const RequestIDHeader = "X-Weir-Request-Id"

type requestIDKey struct{}

// JSON writes body with the given status.
func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // the client may be gone
}

// maxJSONBody bounds admin API request bodies.
const maxJSONBody = 64 << 10

// DecodeJSON reads a JSON request body into v. It requires the JSON content
// type, which a cross site HTML form cannot send.
func DecodeJSON(w http.ResponseWriter, r *http.Request, v any) *apierror.Error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return &apierror.Error{
			Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type",
			Message: "Content type must be application/json",
		}
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		// The decoder error can quote the body, so it is not returned.
		return &apierror.Error{Status: http.StatusBadRequest, Code: "invalid_body", Message: "Request body is not valid"}
	}
	return nil
}

// RequestID assigns a ULID to each request. A value sent by the client is
// ignored, so it cannot put content into the logs.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := ulid.Make().String()
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// RequestIDFrom returns the ID set by RequestID.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// statusWriter records the status code.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 && status >= http.StatusOK {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach Flush for streaming.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Log writes one line per request: no body, headers, query string or raw path.
func Log(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}
			defer func() {
				route := "unmatched"
				if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
					route = rc.RoutePattern()
				}
				status := sw.status
				if status == 0 {
					status = http.StatusOK
				}
				logger.LogAttrs(r.Context(), slog.LevelInfo, "request",
					slog.String("request_id", RequestIDFrom(r.Context())),
					slog.String("method", method(r.Method)),
					slog.String("route", route),
					slog.Int("status", status),
					slog.Duration("duration", time.Since(start)))
			}()
			next.ServeHTTP(sw, r)
		})
	}
}

// method limits the logged value to known methods, as clients may send any token.
func method(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return m
	}
	return "OTHER"
}

// Recover turns a panic into a 500. The panic value is not logged because it may
// quote request content; only its type and the stack are.
func Recover(logger *slog.Logger, writeError func(http.ResponseWriter, *apierror.Error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sw := &statusWriter{ResponseWriter: w}
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(v)
				}
				logger.LogAttrs(r.Context(), slog.LevelError, "panic",
					slog.String("request_id", RequestIDFrom(r.Context())),
					slog.String("panic_type", fmt.Sprintf("%T", v)),
					slog.String("stack", string(debug.Stack())))
				if sw.status != 0 {
					panic(http.ErrAbortHandler) // cut a half written response
				}
				writeError(sw, &apierror.Error{
					Status: http.StatusInternalServerError, Code: "internal_error",
					Type: "weir_error", Message: "Internal error",
				})
			}()
			next.ServeHTTP(sw, r)
		})
	}
}

// Timeout puts a deadline on the request context. Do not use it on streaming
// routes, which have their own route timeouts.
func Timeout(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
