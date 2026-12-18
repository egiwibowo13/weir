package httpx

import (
	"encoding/base64"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

// PageRequest is a cursor page over rows ordered by their UUID v7 ID.
type PageRequest struct {
	After uuid.UUID // zero starts at the beginning
	Limit int
}

// Page is the list response of the admin API (plan 7.3).
type Page[T any] struct {
	Data       []T     `json:"data"`
	NextCursor *string `json:"next_cursor"`
}

// ParsePage reads ?limit and ?cursor.
func ParsePage(r *http.Request) (PageRequest, *apierror.Error) {
	out := PageRequest{Limit: defaultLimit}
	invalid := func(field string) *apierror.Error {
		return &apierror.Error{
			Status: http.StatusBadRequest, Code: "validation_failed", Message: "Check the fields",
			Fields: map[string]string{field: "Not valid"},
		}
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			return out, invalid("limit")
		}
		out.Limit = n
	}
	if v := r.URL.Query().Get("cursor"); v != "" {
		raw, err := base64.RawURLEncoding.DecodeString(v)
		if err != nil {
			return out, invalid("cursor")
		}
		id, err := uuid.FromBytes(raw)
		if err != nil {
			return out, invalid("cursor")
		}
		out.After = id
	}
	return out, nil
}

// NewPage builds a response from rows fetched with Limit+1, so it knows whether
// another page exists.
func NewPage[T any](rows []T, limit int, id func(T) uuid.UUID) Page[T] {
	page := Page[T]{Data: rows}
	if len(rows) > limit {
		page.Data = rows[:limit]
		last := id(rows[limit-1])
		cursor := base64.RawURLEncoding.EncodeToString(last[:])
		page.NextCursor = &cursor
	}
	if page.Data == nil {
		page.Data = []T{}
	}
	return page
}
