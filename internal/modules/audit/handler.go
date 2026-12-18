package audit

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/audit/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

const (
	defaultLimit = 50
	maxLimit     = 200
	maxSearch    = 200
)

func (m *Module) listEvents(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	f, invalid := parseFilter(query)
	if invalid != nil {
		writeInvalid(w, invalid)
		return
	}
	limit, at := defaultLimit, newest()
	if v := query.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			writeInvalid(w, map[string]string{"limit": "Not valid"})
			return
		}
		limit = n
	}
	if v := query.Get("cursor"); v != "" {
		p, ok := parseCursor(v)
		if !ok {
			writeInvalid(w, map[string]string{"cursor": "Not valid"})
			return
		}
		at = p
	}

	rows, next, err := m.search(r.Context(), f, at, limit)
	if err != nil {
		m.fail(w, r, "audit events could not be read", err)
		return
	}
	events, err := m.describe(r.Context(), rows)
	if err != nil {
		m.fail(w, r, "audit events could not be read", err)
		return
	}
	page := httpx.Page[eventView]{Data: make([]eventView, len(events))}
	for i, ev := range events {
		page.Data[i] = ev.eventView
	}
	if next != nil {
		cursor := next.cursor()
		page.NextCursor = &cursor
	}
	httpx.JSON(w, http.StatusOK, page)
}

func (m *Module) getEvent(w http.ResponseWriter, r *http.Request) {
	row, err := m.event(r.Context(), clean(chi.URLParam(r, "id")))
	if errors.Is(err, errEventNotFound) {
		apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Message: "Event not found"})
		return
	}
	if err != nil {
		m.fail(w, r, "audit event could not be read", err)
		return
	}
	events, err := m.describe(r.Context(), []dbgen.AuditEvent{row})
	if err != nil {
		m.fail(w, r, "audit event could not be read", err)
		return
	}
	httpx.JSON(w, http.StatusOK, events[0])
}

func (m *Module) verifyEvents(w http.ResponseWriter, r *http.Request) {
	result, err := m.svc.Verify(r.Context())
	if err != nil {
		m.fail(w, r, "audit chain could not be verified", err)
		return
	}
	httpx.JSON(w, http.StatusOK, result)
}

// parseFilter reads the filters shared by the list and the export. It returns
// the invalid fields, never their values.
func parseFilter(query url.Values) (filter, map[string]string) {
	f := filter{from: firstTime, to: lastTime}
	invalid := map[string]string{}
	if v := query.Get("application_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			f.applicationID = &id
		} else {
			invalid["application_id"] = "Not valid"
		}
	}
	if v := query.Get("data_class"); v != "" {
		switch class := dbgen.DataClass(v); class {
		case dbgen.DataClassPublic, dbgen.DataClassInternal, dbgen.DataClassConfidential, dbgen.DataClassRestricted:
			f.dataClass = &class
		default:
			invalid["data_class"] = "Not valid"
		}
	}
	if v := query.Get("decision"); v != "" {
		switch decision := dbgen.Decision(v); decision {
		case dbgen.DecisionAllowed, dbgen.DecisionMasked, dbgen.DecisionKeptLocal, dbgen.DecisionBlocked,
			dbgen.DecisionLoggedOnly, dbgen.DecisionRateLimited, dbgen.DecisionBudgetBlocked, dbgen.DecisionError:
			f.decision = &decision
		default:
			invalid["decision"] = "Not valid"
		}
	}
	if v := strings.TrimSpace(clean(query.Get("q"))); v != "" {
		if utf8.RuneCountInString(v) > maxSearch {
			invalid["q"] = "Too long"
		} else {
			f.search = &v
		}
	}
	for name, bound := range map[string]*time.Time{"from": &f.from, "to": &f.to} {
		if v := query.Get(name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil || t.Year() < 1 || t.Year() > 9998 {
				invalid[name] = "Not valid"
				continue
			}
			*bound = t.UTC()
		}
	}
	if len(invalid) > 0 {
		return f, invalid
	}
	return f, nil
}

func writeInvalid(w http.ResponseWriter, fields map[string]string) {
	apierror.WriteAdmin(w, &apierror.Error{
		Status: http.StatusBadRequest, Code: "validation_failed", Message: "Check the fields", Fields: fields,
	})
}

// fail answers with an internal error and logs the cause. The query is not
// logged, as a search may hold anything an admin pasted.
func (m *Module) fail(w http.ResponseWriter, r *http.Request, message string, err error) {
	m.logFailure(r, message, err)
	apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "Internal error"})
}

func (m *Module) logFailure(r *http.Request, message string, err error) {
	m.logger.ErrorContext(r.Context(), message,
		slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
}
