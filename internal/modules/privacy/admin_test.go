package privacy

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/privacy/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

// adminMem keeps what an admin sets in memory.
type adminMem struct{ memStore }

func (m *adminMem) PatchDetectorOverride(_ context.Context, a dbgen.PatchDetectorOverrideParams) (dbgen.DetectorOverride, error) {
	for i, o := range m.overrides {
		if o.DetectorID == a.DetectorID {
			if a.SetEnabled {
				m.overrides[i].Enabled = a.Enabled
			}
			if a.SetClass {
				m.overrides[i].DataClass = a.DataClass
			}
			return m.overrides[i], nil
		}
	}
	o := dbgen.DetectorOverride{DetectorID: a.DetectorID, Enabled: !a.SetEnabled || a.Enabled}
	if a.SetClass {
		o.DataClass = a.DataClass
	}
	m.overrides = append(m.overrides, o)
	return o, nil
}

func (m *adminMem) PatchCustomDetector(_ context.Context, a dbgen.PatchCustomDetectorParams) (dbgen.CustomDetector, error) {
	for i, d := range m.custom {
		if d.DetectorID == a.DetectorID {
			if a.SetEnabled {
				m.custom[i].Enabled = a.Enabled
			}
			if a.SetClass {
				m.custom[i].DataClass = *a.DataClass
			}
			return m.custom[i], nil
		}
	}
	return dbgen.CustomDetector{}, pgx.ErrNoRows
}

func (m *adminMem) CreateCustomDetector(_ context.Context, a dbgen.CreateCustomDetectorParams) (dbgen.CustomDetector, error) {
	d := dbgen.CustomDetector{
		ID: a.ID, DetectorID: a.DetectorID, Name: a.Name, Kind: a.Kind, Pattern: a.Pattern, Words: a.Words,
		DataClass: a.DataClass, Enabled: a.Enabled,
	}
	m.custom = append(m.custom, d)
	return d, nil
}

func (m *adminMem) DeleteCustomDetector(_ context.Context, id uuid.UUID) (string, error) {
	for i, d := range m.custom {
		if d.ID == id {
			m.custom = slices.Delete(m.custom, i, i+1)
			return d.DetectorID, nil
		}
	}
	return "", pgx.ErrNoRows
}

type fakeHits map[string]int64

func (f fakeHits) DetectionHits24h(context.Context) (map[string]int64, error) { return f, nil }

// adminRig is the admin API on an in memory store, with an engine that reads the
// same settings.
type adminRig struct {
	admin  *admin
	store  *adminMem
	router chi.Router
	engine Engine
	now    *testClock
}

func newRig(t *testing.T) *adminRig {
	t.Helper()
	now := &testClock{now: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)}
	store := &adminMem{}
	classes := &classifier{store: store, clock: now}
	a := newAdmin(Deps{}, store, classes)
	a.logger = slog.New(slog.DiscardHandler)
	a.hits = fakeHits{"EMAIL": 12}
	r := chi.NewRouter()
	a.routes(r)
	packs := &packed{all: builtin(), timeout: defaultTimeout, clock: now, logger: slog.New(slog.DiscardHandler), admin: classes.load}
	return &adminRig{admin: a, store: store, router: r, engine: packs, now: now}
}

func (g *adminRig) do(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	g.router.ServeHTTP(rec, req)
	return rec
}

func (g *adminRig) types(t *testing.T, text string) []string {
	t.Helper()
	found, err := g.engine.Scan(context.Background(), []string{text})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range found.Texts[0] {
		out = append(out, s.Type)
	}
	slices.Sort(out)
	return out
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%v: %s", err, rec.Body.String())
	}
	return out
}

type errorBody struct {
	Error struct {
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	} `json:"error"`
}

func TestDeriveID(t *testing.T) {
	tests := map[string]string{
		"Member number":      "CUSTOM_MEMBER_NUMBER",
		"  contract-no. 7 ":  "CUSTOM_CONTRACT_NO_7",
		"NIK":                "CUSTOM_NIK",
		"nomor anggota (ID)": "CUSTOM_NOMOR_ANGGOTA_ID",
		"???":                "",
		"日本語":                "",
		"":                   "",
	}
	for name, want := range tests {
		got := deriveID(name)
		if got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
		if got != "" && !customID.MatchString(got) {
			t.Errorf("%q does not match the custom ID format", got)
		}
	}
	if got := deriveID(strings.Repeat("ab ", 60)); len(got) > 64 || !customID.MatchString(got) {
		t.Errorf("long name: %q", got)
	}
}

func TestListDetectors(t *testing.T) {
	g := newRig(t)
	rec := g.do(t, http.MethodGet, "/detectors", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	list := decode[struct{ Data []detectorView }](t, rec).Data
	byID := map[string]detectorView{}
	for _, d := range list {
		byID[d.DetectorID] = d
	}
	if _, ok := byID["ORG"]; ok {
		t.Error("ORG is listed without the NER service")
	}
	email := byID["EMAIL"]
	if email.Pack != "global" || !email.Enabled || email.Hits24h != 12 || email.DataClass != ClassConfidential || email.CustomID != nil {
		t.Errorf("email: %+v", email)
	}
	if byID["JWT"].Pack != "secrets" || byID["PERSON"].Pack != "indonesia" {
		t.Errorf("packs: %+v %+v", byID["JWT"], byID["PERSON"])
	}
	for _, info := range builtinInfo {
		if _, ok := builtinClasses[info.id]; !ok {
			t.Errorf("%s has no class", info.id)
		}
	}
}

func TestCreateCustomDetector(t *testing.T) {
	g := newRig(t)
	rec := g.do(t, http.MethodPost, "/detectors/custom", map[string]any{
		"name": "Member number", "kind": "pattern", "pattern": `MBR\d{8}`, "data_class": "restricted",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	view := decode[detectorView](t, rec)
	if view.DetectorID != "CUSTOM_MEMBER_NUMBER" || view.Pack != "custom" || view.DataClass != ClassRestricted || view.CustomID == nil || !view.Enabled {
		t.Errorf("view: %+v", view)
	}

	// The next scan finds it without waiting for the cache.
	text := "member MBR20481937 asks"
	if got := g.types(t, text); !slices.Equal(got, []string{"CUSTOM_MEMBER_NUMBER"}) {
		t.Errorf("types %v", got)
	}
	class, err := g.admin.classes.Classify(context.Background(), ScanResult{Texts: [][]Span{{{Type: "CUSTOM_MEMBER_NUMBER"}}}}, ClassPublic)
	if err != nil || class.Class != ClassRestricted {
		t.Errorf("class %v, %v", class, err)
	}
	// The same name again is a conflict from the database, see
	// TestCustomDetectorsOnPostgres.
}

func TestCreateCustomDetectorValidation(t *testing.T) {
	long := strings.Repeat("a", 501)
	tests := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"no name", map[string]any{"name": " ", "kind": "pattern", "pattern": "a", "data_class": "internal"}, "name"},
		{"name without letters", map[string]any{"name": "***", "kind": "pattern", "pattern": "a", "data_class": "internal"}, "name"},
		{"unknown class", map[string]any{"name": "A", "kind": "pattern", "pattern": "a", "data_class": "secret"}, "data_class"},
		{"unknown kind", map[string]any{"name": "A", "kind": "regex", "pattern": "a", "data_class": "internal"}, "kind"},
		{"no pattern", map[string]any{"name": "A", "kind": "pattern", "data_class": "internal"}, "pattern"},
		{"not RE2", map[string]any{"name": "A", "kind": "pattern", "pattern": "a(?=b)", "data_class": "internal"}, "pattern"},
		{"too long", map[string]any{"name": "A", "kind": "pattern", "pattern": long, "data_class": "internal"}, "pattern"},
		{"pattern and words", map[string]any{"name": "A", "kind": "pattern", "pattern": "a", "words": []string{"b"}, "data_class": "internal"}, "words"},
		{"dictionary with pattern", map[string]any{"name": "A", "kind": "dictionary", "pattern": "a", "data_class": "internal"}, "pattern"},
		{"dictionary without words", map[string]any{"name": "A", "kind": "dictionary", "words": []string{}, "data_class": "internal"}, "words"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newRig(t)
			rec := g.do(t, http.MethodPost, "/detectors/custom", tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			body := decode[errorBody](t, rec)
			if body.Error.Code != "validation_failed" || body.Error.Fields[tt.field] == "" {
				t.Errorf("body: %+v", body)
			}
			if len(g.store.custom) != 0 {
				t.Error("something was saved")
			}
			if strings.Contains(rec.Body.String(), "a(?=b)") {
				t.Error("the pattern is quoted in the error")
			}
		})
	}
}

func TestCustomWordList(t *testing.T) {
	g := newRig(t)
	rec := g.do(t, http.MethodPost, "/detectors/custom", map[string]any{
		"name": "Project names", "kind": "dictionary", "words": []string{"Falcon", "Project Heron"}, "data_class": "confidential",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if got := g.types(t, "about project heron and falcon"); !slices.Equal(got, []string{"CUSTOM_PROJECT_NAMES", "CUSTOM_PROJECT_NAMES"}) {
		t.Errorf("types %v", got)
	}
}

func TestTestPattern(t *testing.T) {
	tests := []struct {
		name string
		body map[string]any
		code int
		want []matchBody
	}{
		{"one match", map[string]any{"pattern": `MBR\d{8}`, "sample": "Please check member MBR20481937 for renewal"}, 200, []matchBody{{20, 31}}},
		{"no match", map[string]any{"pattern": `MBR\d{8}`, "sample": "nothing"}, 200, []matchBody{}},
		{"bytes not characters", map[string]any{"pattern": `X\d`, "sample": "é X1"}, 200, []matchBody{{3, 5}}},
		{"words", map[string]any{"words": []string{"falcon"}, "sample": "The Falcon"}, 200, []matchBody{{4, 10}}},
		{"not RE2", map[string]any{"pattern": `(?=a)`, "sample": "a"}, 400, nil},
		{"both", map[string]any{"pattern": "a", "words": []string{"a"}, "sample": "a"}, 400, nil},
		{"neither", map[string]any{"sample": "a"}, 400, nil},
		{"sample too long", map[string]any{"pattern": "a", "sample": strings.Repeat("a", maxSample+1)}, 400, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newRig(t)
			rec := g.do(t, http.MethodPost, "/detectors/custom/test", tt.body)
			if rec.Code != tt.code {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			if tt.code == 200 {
				got := decode[struct{ Matches []matchBody }](t, rec).Matches
				if !slices.Equal(got, tt.want) {
					t.Errorf("got %v, want %v", got, tt.want)
				}
				if len(g.store.custom) != 0 {
					t.Error("a test saved something")
				}
			}
		})
	}
}

func TestPatchBuiltinDetector(t *testing.T) {
	g := newRig(t)
	const text = "mail rina@contoh.co.id"
	if got := g.types(t, text); !slices.Equal(got, []string{"EMAIL"}) {
		t.Fatalf("before: %v", got)
	}

	rec := g.do(t, http.MethodPatch, "/detectors/EMAIL", map[string]any{"enabled": false, "data_class": "restricted"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	view := decode[detectorView](t, rec)
	if view.Enabled || view.DataClass != ClassRestricted {
		t.Errorf("view: %+v", view)
	}
	// The cache of the engine is dropped, so the change applies at once.
	if got := g.types(t, text); len(got) != 0 {
		t.Errorf("a detector that is off still finds %v", got)
	}

	// Only the class: the switch stays.
	rec = g.do(t, http.MethodPatch, "/detectors/EMAIL", map[string]any{"data_class": "internal"})
	if view = decode[detectorView](t, rec); view.Enabled || view.DataClass != ClassInternal {
		t.Errorf("view: %+v", view)
	}
	// A null class restores the default, and enabled turns it on again.
	rec = g.do(t, http.MethodPatch, "/detectors/EMAIL", map[string]any{"enabled": true, "data_class": nil})
	if view = decode[detectorView](t, rec); !view.Enabled || view.DataClass != ClassConfidential {
		t.Errorf("view: %+v", view)
	}
	if got := g.types(t, text); !slices.Equal(got, []string{"EMAIL"}) {
		t.Errorf("after: %v", got)
	}
}

func TestPatchRules(t *testing.T) {
	tests := []struct {
		name, path string
		body       map[string]any
		code       int
	}{
		{"secrets cannot be turned off", "/detectors/JWT", map[string]any{"enabled": false}, 400},
		{"secrets can be reclassified", "/detectors/JWT", map[string]any{"data_class": "restricted"}, 200},
		{"unknown detector", "/detectors/NOPE", map[string]any{"enabled": false}, 404},
		{"unknown custom detector", "/detectors/CUSTOM_NOPE", map[string]any{"enabled": false}, 404},
		{"unknown class", "/detectors/EMAIL", map[string]any{"data_class": "secret"}, 400},
		{"unknown field", "/detectors/EMAIL", map[string]any{"name": "x"}, 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newRig(t)
			if rec := g.do(t, http.MethodPatch, tt.path, tt.body); rec.Code != tt.code {
				t.Errorf("status %d: %s", rec.Code, rec.Body)
			}
		})
	}
}

// Secret detection ignores an override that was written to the table anyway.
func TestSecretsStayOnWithAnOverrideRow(t *testing.T) {
	g := newRig(t)
	g.store.overrides = []dbgen.DetectorOverride{{DetectorID: "JWT", Enabled: false}}
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijklmnopqrstuvwxyz123456"
	if got := g.types(t, "token "+jwt); !slices.Equal(got, []string{"JWT"}) {
		t.Errorf("types %v", got)
	}
}

func TestPatchAndDeleteCustomDetector(t *testing.T) {
	g := newRig(t)
	rec := g.do(t, http.MethodPost, "/detectors/custom", map[string]any{
		"name": "Contract", "kind": "pattern", "pattern": `CT-\d{5}`, "data_class": "internal",
	})
	created := decode[detectorView](t, rec)
	const text = "see CT-12345"

	rec = g.do(t, http.MethodPatch, "/detectors/CUSTOM_CONTRACT", map[string]any{"enabled": false})
	if view := decode[detectorView](t, rec); view.Enabled {
		t.Errorf("view: %+v", view)
	}
	if got := g.types(t, text); len(got) != 0 {
		t.Errorf("a custom detector that is off finds %v", got)
	}
	// A disabled custom detector keeps its class for what was found before.
	if rec = g.do(t, http.MethodPatch, "/detectors/CUSTOM_CONTRACT", map[string]any{"data_class": nil}); rec.Code != http.StatusBadRequest {
		t.Errorf("null class: status %d", rec.Code)
	}
	g.do(t, http.MethodPatch, "/detectors/CUSTOM_CONTRACT", map[string]any{"enabled": true, "data_class": "restricted"})
	if got := g.types(t, text); !slices.Equal(got, []string{"CUSTOM_CONTRACT"}) {
		t.Errorf("types %v", got)
	}

	if rec = g.do(t, http.MethodDelete, "/detectors/custom/"+created.CustomID.String(), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: status %d", rec.Code)
	}
	if got := g.types(t, text); len(got) != 0 {
		t.Errorf("a deleted detector finds %v", got)
	}
	for _, id := range []string{created.CustomID.String(), "not-a-uuid"} {
		if rec = g.do(t, http.MethodDelete, "/detectors/custom/"+id, nil); rec.Code != http.StatusNotFound {
			t.Errorf("delete %s: status %d", id, rec.Code)
		}
	}
}

// With the NER service on, turning a type off also hides it from the service.
func TestGateHidesTypes(t *testing.T) {
	inner := returns("NER", Span{Type: "PERSON", Start: 0, End: 3}, Span{Type: "ORG", Start: 4, End: 7})
	d := gate(inner, map[string]bool{"PERSON": true})
	spans, err := d.Detect(context.Background(), "abc def")
	if err != nil || len(spans) != 1 || spans[0].Type != "ORG" {
		t.Errorf("got %v, %v", spans, err)
	}
}

// TestCustomDetectorsOnPostgres runs the whole admin API against the queries.
func TestCustomDetectorsOnPostgres(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	m := New(Deps{DB: database, Clock: clock.System{}})
	r := chi.NewRouter()
	m.Routes(r)
	do := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		_ = json.NewEncoder(&buf).Encode(body)
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	scan := func() []string {
		found, err := m.Service().Scan(ctx, []string{"member MBR20481937 and rina@contoh.co.id"})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range found.Texts[0] {
			out = append(out, s.Type)
		}
		return out
	}
	if got := scan(); !slices.Equal(got, []string{"EMAIL"}) {
		t.Fatalf("before: %v", got)
	}

	body := map[string]any{"name": "Member number", "kind": "pattern", "pattern": `MBR\d{8}`, "data_class": "restricted"}
	rec := do(http.MethodPost, "/detectors/custom", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	created := decode[detectorView](t, rec)
	if dup := do(http.MethodPost, "/detectors/custom", body); dup.Code != http.StatusConflict {
		t.Errorf("duplicate: %d", dup.Code)
	}
	if got := scan(); !slices.Equal(got, []string{"CUSTOM_MEMBER_NUMBER", "EMAIL"}) {
		t.Errorf("after create: %v", got)
	}

	if rec = do(http.MethodPatch, "/detectors/EMAIL", map[string]any{"enabled": false}); rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	if got := scan(); !slices.Equal(got, []string{"CUSTOM_MEMBER_NUMBER"}) {
		t.Errorf("after patch: %v", got)
	}
	list := decode[struct{ Data []detectorView }](t, do(http.MethodGet, "/detectors", nil)).Data
	if i := slices.IndexFunc(list, func(d detectorView) bool { return d.DetectorID == "EMAIL" }); i < 0 || list[i].Enabled {
		t.Errorf("list: %+v", list)
	}

	if rec = do(http.MethodDelete, "/detectors/custom/"+created.CustomID.String(), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if got := scan(); len(got) != 0 {
		t.Errorf("after delete: %v", got)
	}
}
