package usage

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/modules/usage/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// alertBody is an alert as the admin API shows it. Messages hold no sensitive data.
type alertBody struct {
	ID         uuid.UUID  `json:"id"`
	Kind       string     `json:"kind"`
	Severity   string     `json:"severity"`
	Message    string     `json:"message"`
	RefType    *string    `json:"ref_type"`
	RefID      *uuid.UUID `json:"ref_id"`
	ResolvedAt *time.Time `json:"resolved_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

func toAlertBody(a dbgen.Alert) alertBody {
	return alertBody{
		ID: a.ID, Kind: a.Kind, Severity: a.Severity, Message: a.Message,
		RefType: a.RefType, RefID: a.RefID, ResolvedAt: a.ResolvedAt, CreatedAt: a.CreatedAt.UTC(),
	}
}

func (m *Module) listAlerts(w http.ResponseWriter, r *http.Request) {
	page, apiErr := httpx.ParsePage(r)
	if apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	openOnly := false
	if v := r.URL.Query().Get("open"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			apierror.WriteAdmin(w, &apierror.Error{
				Status: http.StatusBadRequest, Code: "validation_failed", Message: "Check the fields",
				Fields: map[string]string{"open": "Must be true or false"},
			})
			return
		}
		openOnly = b
	}
	rows, err := dbgen.New(m.deps.DB.Pool).ListAlertsPage(r.Context(), dbgen.ListAlertsPageParams{
		After: page.After, OpenOnly: openOnly, Max: int32(page.Limit + 1),
	})
	if err != nil {
		m.fail(w, r, fmt.Errorf("usage: list alerts: %w", err))
		return
	}
	result := httpx.NewPage(rows, page.Limit, func(a dbgen.Alert) uuid.UUID { return a.ID })
	data := make([]alertBody, len(result.Data))
	for i, a := range result.Data {
		data[i] = toAlertBody(a)
	}
	httpx.JSON(w, http.StatusOK, httpx.Page[alertBody]{Data: data, NextCursor: result.NextCursor})
}

func (m *Module) resolveAlert(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		notFound(w)
		return
	}
	row, err := dbgen.New(m.deps.DB.Pool).ResolveAlertByID(r.Context(), dbgen.ResolveAlertByIDParams{Now: m.deps.Clock.Now(), ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		notFound(w)
		return
	}
	if err != nil {
		m.fail(w, r, fmt.Errorf("usage: resolve alert: %w", err))
		return
	}
	if m.deps.Audit != nil {
		ev := audit.Event{Kind: audit.KindAdmin, Action: "alert_resolved", TargetType: "alert", TargetID: id.String()}
		if admin, ok := identity.AdminFrom(r.Context()); ok {
			ev.AdminID = &admin.ID
		}
		m.deps.Audit.Write(ev)
	}
	httpx.JSON(w, http.StatusOK, toAlertBody(row))
}
