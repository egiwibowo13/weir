package usage

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAlertRoutes(t *testing.T) {
	database, key, _, _ := usageFixture(t)
	m := New(Deps{DB: database, Clock: &fixedClock{at: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}})
	ctx := context.Background()
	other := uuid.New()
	if err := m.Service().OpenAlert(ctx, "budget_threshold", "warning", "Budget at 80%", "api_key", key); err != nil {
		t.Fatal(err)
	}
	if err := m.Service().OpenAlert(ctx, "provider_down", "critical", "Provider is down", "provider", other); err != nil {
		t.Fatal(err)
	}

	rec := admin(m, http.MethodGet, "/alerts?open=true", "")
	if rec.Code != 200 || strings.Count(rec.Body.String(), `"kind"`) != 2 || !strings.Contains(rec.Body.String(), `"resolved_at":null`) {
		t.Fatalf("open: %d %s", rec.Code, rec.Body)
	}
	if rec := admin(m, http.MethodGet, "/alerts?open=maybe", ""); rec.Code != 400 {
		t.Errorf("bad filter: %d", rec.Code)
	}
	if rec := admin(m, http.MethodGet, "/alerts?limit=1", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), `"next_cursor":null`) {
		t.Errorf("first page: %d %s", rec.Code, rec.Body)
	}

	if err := m.Service().ResolveAlerts(ctx, "provider_down", other); err != nil {
		t.Fatal(err)
	}
	rec = admin(m, http.MethodGet, "/alerts?open=true", "")
	if strings.Count(rec.Body.String(), `"kind"`) != 1 || strings.Contains(rec.Body.String(), "provider_down") {
		t.Errorf("after resolve: %s", rec.Body)
	}
	if rec := admin(m, http.MethodGet, "/alerts", ""); strings.Count(rec.Body.String(), `"kind"`) != 2 {
		t.Errorf("all: %s", rec.Body)
	}

	rec = admin(m, http.MethodGet, "/alerts?open=true", "")
	id := between(rec.Body.String(), `"id":"`, `"`)
	rec = admin(m, http.MethodPost, "/alerts/"+id+"/resolve", "")
	if rec.Code != 200 || strings.Contains(rec.Body.String(), `"resolved_at":null`) {
		t.Errorf("resolve: %d %s", rec.Code, rec.Body)
	}
	if rec := admin(m, http.MethodPost, "/alerts/"+id+"/resolve", ""); rec.Code != 200 {
		t.Errorf("resolve twice: %d", rec.Code)
	}
	if rec := admin(m, http.MethodPost, "/alerts/"+uuid.NewString()+"/resolve", ""); rec.Code != 404 {
		t.Errorf("unknown: %d", rec.Code)
	}
	if rec := admin(m, http.MethodPost, "/alerts/nope/resolve", ""); rec.Code != 404 {
		t.Errorf("bad id: %d", rec.Code)
	}
}

func between(s, from, to string) string {
	_, rest, _ := strings.Cut(s, from)
	out, _, _ := strings.Cut(rest, to)
	return out
}
