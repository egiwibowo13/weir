package audit

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type fakeDirectory struct {
	names Names
	err   error
}

func (f fakeDirectory) Names(context.Context, Refs) (Names, error) { return f.names, f.err }

func get(m *Module, path string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	m.Routes(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

type listed struct {
	Data       []map[string]any `json:"data"`
	NextCursor *string          `json:"next_cursor"`
}

func listEventsPage(t *testing.T, m *Module, query string) listed {
	t.Helper()
	rec := get(m, "/events?"+query)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
	}
	var page listed
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	return page
}

func rules(page listed) (out []string) {
	for _, ev := range page.Data {
		for _, rule := range ev["matched_rules"].([]any) {
			out = append(out, rule.(string))
		}
	}
	return out
}

func TestActivity(t *testing.T) {
	m := New(Deps{DB: migrated(t)})
	app, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	event := func(app uuid.UUID, class, decision, rule string) Event {
		return Event{
			Kind: KindRequest, ApplicationID: &app, DataClass: class, Decision: decision, MatchedRules: []string{rule},
			Mode: "strict", Detections: []Detection{{Type: "EMAIL", Count: 2}}, StatusCode: 200,
		}
	}
	latency := 9 * time.Millisecond
	first := event(app, "restricted", "kept_local", "restricted_stays_local")
	first.LatencyWeir = &latency
	write(t, m, first,
		event(app, "confidential", "blocked", "block_secrets"),
		event(other, "confidential", "masked", "=HYPERLINK(1)"),
	)
	m.UseDirectory(fakeDirectory{names: Names{Applications: map[uuid.UUID]string{app: "@SUM(A1)", other: "Claims, \"EU\""}}})

	all := listEventsPage(t, m, "")
	if want := []string{"=HYPERLINK(1)", "block_secrets", "restricted_stays_local"}; !slices.Equal(rules(all), want) {
		t.Fatalf("newest first: %v", rules(all))
	}
	if all.NextCursor != nil || all.Data[0]["application"] != `Claims, "EU"` || all.Data[0]["model"] != nil {
		t.Errorf("unexpected page: %+v", all)
	}

	// Pages do not overlap and end.
	var seen []string
	query := "limit=2"
	for range 3 {
		page := listEventsPage(t, m, query)
		seen = append(seen, rules(page)...)
		if page.NextCursor == nil {
			break
		}
		query = "limit=2&cursor=" + *page.NextCursor
	}
	if !slices.Equal(seen, rules(all)) {
		t.Errorf("paged: %v", seen)
	}

	id := all.Data[2]["id"].(string)
	for query, want := range map[string][]string{
		"application_id=" + other.String():    {"=HYPERLINK(1)"},
		"data_class=restricted":               {"restricted_stays_local"},
		"decision=blocked":                    {"block_secrets"},
		"q=SECRET":                            {"block_secrets"},
		"q=" + strings.ToLower(id):            {"restricted_stays_local"},
		"q=" + id:                             {"restricted_stays_local"},
		"q=" + id[:12] + "&data_class=public": nil,
		"q=" + id + "&decision=blocked":       nil,
		"q=%25":                               nil,
		"from=2000-01-01T00:00:00Z&to=2001-01-01T00:00:00Z": nil,
	} {
		if got := rules(listEventsPage(t, m, query)); !slices.Equal(got, want) {
			t.Errorf("%s: %v", query, got)
		}
	}

	rec := get(m, "/events/"+id)
	var detail map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil || rec.Code != http.StatusOK {
		t.Fatal(rec.Code, err)
	}
	if detail["latency_weir_ms"] != float64(9) || detail["mode"] != "strict" || len(detail["hash"].(string)) != 64 ||
		detail["cost_usd"] != nil || len(detail["output_detections"].([]any)) != 0 {
		t.Errorf("detail: %s", rec.Body)
	}
	if rec := get(m, "/events/nothing"); rec.Code != http.StatusNotFound {
		t.Error("missing event:", rec.Code)
	}

	rec = get(m, "/events/export.csv")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(rec.Code, rec.Header())
	}
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(rec.Body.String(), "\ufeff"))).ReadAll()
	if err != nil || len(records) != 4 {
		t.Fatalf("%d records, %v", len(records), err)
	}
	column := func(row int, name string) string { return records[row][slices.Index(exportColumns, name)] }
	if column(1, "matched_rules") != "'=HYPERLINK(1)" || column(2, "application") != "'@SUM(A1)" ||
		column(1, "application") != `Claims, "EU"` || column(3, "detected") != "EMAIL:2" {
		t.Errorf("csv: %v", records)
	}
	rec = get(m, "/events/export.csv?decision=blocked")
	if n := strings.Count(rec.Body.String(), "\n"); n != 2 {
		t.Errorf("filtered export has %d lines", n)
	}

	// Names are extras. The trail can be read without them.
	m.UseDirectory(fakeDirectory{err: errors.New("down")})
	if page := listEventsPage(t, m, ""); len(page.Data) != 3 || page.Data[0]["application"] != nil {
		t.Errorf("without names: %+v", page)
	}
}

func TestExportAllPages(t *testing.T) {
	m := New(Deps{DB: migrated(t)})
	events := make([]Event, exportPage+5)
	for i := range events {
		events[i] = admin(i)
	}
	write(t, m, events...)
	rec := get(m, "/events/export.csv")
	if n := strings.Count(rec.Body.String(), "\n"); n != len(events)+1 {
		t.Errorf("%d lines", n)
	}
}

// deadlines records what the handler asks of the connection.
type deadlines struct {
	*httptest.ResponseRecorder
	set []time.Time
}

func (d *deadlines) SetWriteDeadline(t time.Time) error {
	d.set = append(d.set, t)
	return nil
}

func TestExportLimitsEachWrite(t *testing.T) {
	m := New(Deps{DB: migrated(t)})
	events := make([]Event, exportPage+1)
	for i := range events {
		events[i] = admin(i)
	}
	write(t, m, events...)
	r := chi.NewRouter()
	m.Routes(r)
	rec := &deadlines{ResponseRecorder: httptest.NewRecorder()}
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/events/export.csv", nil))

	// One for the header, one for each of the two batches, then none.
	if len(rec.set) != 4 || !rec.set[3].IsZero() {
		t.Fatalf("deadlines: %v", rec.set)
	}
	for i, at := range rec.set[:3] {
		if left := time.Until(at); left <= 0 || left > exportWriteTimeout {
			t.Errorf("deadline %d is %v away", i, left)
		}
	}
}

func TestActivityRefusesBadQueries(t *testing.T) {
	m := New(Deps{})
	for field, path := range map[string]string{
		"application_id": "/events?application_id=x",
		"data_class":     "/events?data_class=secret",
		"decision":       "/events/export.csv?decision=nope",
		"from":           "/events?from=yesterday",
		"to":             "/events/export.csv?to=1",
		"limit":          "/events?limit=201",
		"cursor":         "/events?cursor=bm8",
		"q":              "/events?q=" + strings.Repeat("a", maxSearch+1),
	} {
		rec := get(m, path)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"`+field+`"`) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	for _, path := range []string{"/events", "/events/x", "/events/export.csv"} {
		if rec := get(m, path); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s without a database: %d", path, rec.Code)
		}
	}
}

func TestSafeCell(t *testing.T) {
	for _, s := range []string{"=1+1", "+1", "-1", "@A1", "\tx", "\rx", "\nx", "  =1", "＝1", "＠x"} {
		if got := safeCell(s); got != "'"+s {
			t.Errorf("%q: %q", s, got)
		}
	}
	for _, s := range []string{"", "Support Copilot", "a=b", "12", "2026-12-15T10:00:00Z"} {
		if got := safeCell(s); got != s {
			t.Errorf("%q: %q", s, got)
		}
	}
}
