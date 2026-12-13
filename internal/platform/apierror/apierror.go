// Package apierror defines the OpenAI and admin error formats (plan 7.4).
package apierror

import (
	"encoding/json"
	"net/http"
)

// Error is an error that is safe to send to a client. Message and Fields must
// never contain request content or secrets.
type Error struct {
	Status  int
	Code    string
	Type    string // data plane only, for example "weir_policy"
	Message string
	Fields  map[string]string // admin API only
}

// Error implements error.
func (e *Error) Error() string { return e.Code + ": " + e.Message }

// WriteOpenAI writes the data plane format, compatible with OpenAI SDKs.
func WriteOpenAI(w http.ResponseWriter, e *Error) {
	write(w, e.Status, map[string]any{
		"message": e.Message, "type": e.Type, "code": e.Code, "param": nil,
	})
}

// WriteAdmin writes the admin API format.
func WriteAdmin(w http.ResponseWriter, e *Error) {
	body := map[string]any{"code": e.Code, "message": e.Message}
	if len(e.Fields) > 0 {
		body["fields"] = e.Fields
	}
	write(w, e.Status, body)
}

func write(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": body}) // the client may be gone
}
