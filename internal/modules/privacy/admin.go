package privacy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/modules/privacy/dbgen"
	"github.com/egiwibowo13/weir/internal/modules/privacy/detectors"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// The admin side of the detectors (plan 7.2): the list, the switches and
// classes of the built in detectors, and the custom detectors.

const (
	uniqueViolation = "23505"
	// packNER is the pack of the detectors that need the NER service.
	packNER = "ner"
	// maxNameLength bounds the name of a custom detector.
	maxNameLength = 80
	// maxSample bounds the text a pattern is tried on.
	maxSample = 20000
)

// customID is what the ID of every custom detector looks like. Tokens carry it.
var customID = regexp.MustCompile(`^CUSTOM_[A-Z0-9_]+$`)

// builtinInfo describes the detectors that ship with Weir. The order is the
// order of the list.
var builtinInfo = []struct{ id, name, method string }{
	{"EMAIL", "Email address", "Pattern"},
	{"PHONE", "Phone number", "Pattern"},
	{"CREDIT_CARD", "Card number", "Pattern and Luhn check"},
	{"IBAN", "IBAN", "Pattern and checksum"},
	{"IP_ADDRESS", "IP address", "Pattern"},
	{"URL_WITH_TOKEN", "URL with token", "Pattern"},
	{"HEALTH_TERMS", "Health terms", "Dictionary"},
	{"ID_NIK", "NIK", "Pattern and region code"},
	{"ID_NPWP", "NPWP", "Pattern"},
	{"ID_KK", "KK number", "Pattern"},
	{"ID_BPJS", "BPJS number", "Pattern"},
	{"ID_BANK_ACCOUNT", "Bank account", "Pattern"},
	{"ID_PLATE", "Plate number", "Pattern"},
	{"PERSON", "Person name", "Name list and model"},
	{"ADDRESS", "Address", "Pattern and model"},
	{"ORG", "Organization", "Model"},
	{"SECRET_API_KEY", "API key", "Pattern"},
	{"PRIVATE_KEY", "Private key", "Pattern"},
	{"JWT", "JWT", "Pattern"},
	{"DB_CONNECTION", "Connection string", "Pattern"},
}

// alwaysOn reports whether a built in type belongs to the secrets pack, which
// cannot be turned off.
func alwaysOn(id string) bool {
	return slices.ContainsFunc(builtin(), func(d Detector) bool {
		return d.ID() == id && d.Pack() == detectors.PackSecrets
	})
}

// packOf returns the pack of a built in type.
func packOf(id string) string {
	for _, d := range builtin() {
		if d.ID() == id {
			return d.Pack()
		}
	}
	return packNER
}

// HitSource counts what was detected. The reporting module implements it.
type HitSource interface {
	// DetectionHits24h returns the number of values found in the last 24
	// hours, by detector type.
	DetectionHits24h(ctx context.Context) (map[string]int64, error)
}

// adminStore reads and writes what an admin sets.
type adminStore interface {
	classStore
	PatchDetectorOverride(ctx context.Context, arg dbgen.PatchDetectorOverrideParams) (dbgen.DetectorOverride, error)
	PatchCustomDetector(ctx context.Context, arg dbgen.PatchCustomDetectorParams) (dbgen.CustomDetector, error)
	CreateCustomDetector(ctx context.Context, arg dbgen.CreateCustomDetectorParams) (dbgen.CustomDetector, error)
	DeleteCustomDetector(ctx context.Context, id uuid.UUID) (string, error)
}

func (s dbStore) queries() *dbgen.Queries { return dbgen.New(s.db.Pool) }

func (s dbStore) PatchDetectorOverride(ctx context.Context, arg dbgen.PatchDetectorOverrideParams) (dbgen.DetectorOverride, error) {
	return s.queries().PatchDetectorOverride(ctx, arg)
}

func (s dbStore) PatchCustomDetector(ctx context.Context, arg dbgen.PatchCustomDetectorParams) (dbgen.CustomDetector, error) {
	return s.queries().PatchCustomDetector(ctx, arg)
}

func (s dbStore) CreateCustomDetector(ctx context.Context, arg dbgen.CreateCustomDetectorParams) (dbgen.CustomDetector, error) {
	return s.queries().CreateCustomDetector(ctx, arg)
}

func (s dbStore) DeleteCustomDetector(ctx context.Context, id uuid.UUID) (string, error) {
	return s.queries().DeleteCustomDetector(ctx, id)
}

// Errors of the admin API.
var errNotFound = errors.New("privacy: detector not found")

type validationError map[string]string

func (e validationError) Error() string { return "privacy: invalid detector" }

type conflictError struct{ code, message string }

func (e conflictError) Error() string { return e.code }

// admin implements the admin API of the detectors.
type admin struct {
	store   adminStore
	classes *classifier
	audit   audit.Writer
	logger  *slog.Logger
	ner     bool // whether the NER service is on

	hits HitSource // set before serving; nil counts nothing
}

func newAdmin(deps Deps, store adminStore, classes *classifier) *admin {
	return &admin{store: store, classes: classes, audit: deps.Audit, logger: deps.Logger, ner: deps.NER.Enabled}
}

// DetectorView is one row of the detector list.
type detectorView struct {
	DetectorID string     `json:"detector_id"`
	Name       string     `json:"name"`
	Pack       string     `json:"pack"`
	Method     string     `json:"method"`
	DataClass  DataClass  `json:"data_class"`
	Enabled    bool       `json:"enabled"`
	Hits24h    int64      `json:"hits_24h"`
	CustomID   *uuid.UUID `json:"custom_id"`
}

// list returns the built in and the custom detectors. It reads the database,
// never the cache.
func (a *admin) list(ctx context.Context) ([]detectorView, error) {
	overrides, err := a.store.ListDetectorOverrides(ctx)
	if err != nil {
		return nil, fmt.Errorf("privacy: list detector overrides: %w", err)
	}
	custom, err := a.store.ListCustomDetectors(ctx)
	if err != nil {
		return nil, fmt.Errorf("privacy: list custom detectors: %w", err)
	}
	var hits map[string]int64
	if a.hits != nil {
		if hits, err = a.hits.DetectionHits24h(ctx); err != nil {
			a.logger.WarnContext(ctx, "detector hits could not be read", slog.String("error", err.Error()))
		}
	}

	set := map[string]dbgen.DetectorOverride{}
	for _, o := range overrides {
		set[o.DetectorID] = o
	}
	out := make([]detectorView, 0, len(builtinInfo)+len(custom))
	for _, info := range builtinInfo {
		if info.id == "ORG" && !a.ner {
			continue // only the NER service finds organizations
		}
		view := detectorView{
			DetectorID: info.id, Name: info.name, Pack: packOf(info.id), Method: info.method,
			DataClass: builtinClasses[info.id], Enabled: true, Hits24h: hits[info.id],
		}
		if o, ok := set[info.id]; ok {
			view.Enabled = o.Enabled || alwaysOn(info.id)
			if o.DataClass != nil {
				view.DataClass = DataClass(*o.DataClass)
			}
		}
		out = append(out, view)
	}
	for _, d := range custom {
		id := d.ID
		out = append(out, detectorView{
			DetectorID: d.DetectorID, Name: d.Name, Pack: detectors.PackCustom, Method: customMethod(d.Kind),
			DataClass: DataClass(d.DataClass), Enabled: d.Enabled, Hits24h: hits[d.DetectorID], CustomID: &id,
		})
	}
	return out, nil
}

func customMethod(kind string) string {
	if kind == "dictionary" {
		return "Your word list"
	}
	return "Your pattern"
}

func (a *admin) find(ctx context.Context, id string) (detectorView, error) {
	views, err := a.list(ctx)
	if err != nil {
		return detectorView{}, err
	}
	for _, v := range views {
		if v.DetectorID == id {
			return v, nil
		}
	}
	return detectorView{}, errNotFound
}

type detectorPatch struct {
	Enabled   *bool                  `json:"enabled"`
	DataClass httpx.Optional[string] `json:"data_class"`
}

func parseClass(value string) (DataClass, bool) {
	class := DataClass(value)
	return class, slices.Contains(ranked, class)
}

// update turns a detector on or off, or sets its data class. A null class goes
// back to the default.
func (a *admin) update(ctx context.Context, id string, patch detectorPatch) (detectorView, error) {
	var class *dbgen.DataClass
	if patch.DataClass.Set && patch.DataClass.Value != nil {
		c, ok := parseClass(*patch.DataClass.Value)
		if !ok {
			return detectorView{}, validationError{"data_class": "Choose public, internal, confidential or restricted"}
		}
		value := dbgen.DataClass(c)
		class = &value
	}
	isCustom := strings.HasPrefix(id, "CUSTOM_")
	if !isCustom && !slices.ContainsFunc(builtinInfo, func(i struct{ id, name, method string }) bool { return i.id == id }) {
		return detectorView{}, errNotFound
	}
	if patch.Enabled != nil && !*patch.Enabled && alwaysOn(id) {
		return detectorView{}, validationError{"enabled": "Secret detection is always on"}
	}

	var err error
	switch {
	case isCustom && patch.DataClass.Set && class == nil:
		return detectorView{}, validationError{"data_class": "Choose a data class"}
	case isCustom:
		_, err = a.store.PatchCustomDetector(ctx, dbgen.PatchCustomDetectorParams{
			DetectorID: id, SetEnabled: patch.Enabled != nil, Enabled: patch.Enabled != nil && *patch.Enabled,
			SetClass: patch.DataClass.Set, DataClass: class,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return detectorView{}, errNotFound
		}
	default:
		_, err = a.store.PatchDetectorOverride(ctx, dbgen.PatchDetectorOverrideParams{
			DetectorID: id, SetEnabled: patch.Enabled != nil, Enabled: patch.Enabled != nil && *patch.Enabled,
			SetClass: patch.DataClass.Set, DataClass: class,
		})
	}
	if err != nil {
		return detectorView{}, fmt.Errorf("privacy: update detector: %w", err)
	}
	a.classes.invalidate()
	a.record(ctx, "detector_updated", id)
	return a.find(ctx, id)
}

// newCustom is the body that adds a custom detector.
type newCustom struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Pattern   *string  `json:"pattern"`
	Words     []string `json:"words"`
	DataClass string   `json:"data_class"`
}

// create adds a custom detector. Its ID comes from its name.
func (a *admin) create(ctx context.Context, in newCustom) (detectorView, error) {
	fields := validationError{}
	name := strings.TrimSpace(in.Name)
	id := deriveID(name)
	switch {
	case name == "" || utf8.RuneCountInString(name) > maxNameLength:
		fields["name"] = fmt.Sprintf("Enter a name of up to %d characters", maxNameLength)
	case id == "":
		fields["name"] = "Use letters or numbers in the name"
	}
	class, ok := parseClass(in.DataClass)
	if !ok {
		fields["data_class"] = "Choose public, internal, confidential or restricted"
	}
	checkSource(in.Kind, in.Pattern, in.Words, fields)
	if len(fields) > 0 {
		return detectorView{}, fields
	}

	row, err := a.store.CreateCustomDetector(ctx, dbgen.CreateCustomDetectorParams{
		ID: uuid.New(), DetectorID: id, Name: name, Kind: in.Kind,
		Pattern: in.Pattern, Words: in.Words, DataClass: dbgen.DataClass(class), Enabled: true,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return detectorView{}, conflictError{"detector_exists", "A detector with this name already exists"}
	}
	if err != nil {
		return detectorView{}, fmt.Errorf("privacy: create custom detector: %w", err)
	}
	a.classes.invalidate()
	a.record(ctx, "custom_detector_created", row.DetectorID)
	return a.find(ctx, row.DetectorID)
}

// checkSource validates the kind, the pattern and the words of a custom
// detector, and adds what is wrong to fields.
func checkSource(kind string, pattern *string, words []string, fields validationError) {
	switch kind {
	case "pattern":
		switch {
		case pattern == nil:
			fields["pattern"] = "Enter a pattern"
		case len(words) > 0:
			fields["words"] = "A pattern detector has no word list"
		default:
			if _, err := detectors.CompilePattern(*pattern); err != nil {
				fields["pattern"] = sourceMessage(err)
			}
		}
	case "dictionary":
		switch {
		case pattern != nil:
			fields["pattern"] = "A word list detector has no pattern"
		default:
			if _, err := detectors.NewWords("CUSTOM_CHECK", words); err != nil {
				fields["words"] = sourceMessage(err)
			}
		}
	default:
		fields["kind"] = "Choose pattern or dictionary"
	}
}

// sourceMessage turns the error of a pattern or word list into text for the
// admin. It never quotes them.
func sourceMessage(err error) string {
	switch {
	case errors.Is(err, detectors.ErrPatternEmpty):
		return "Enter a pattern"
	case errors.Is(err, detectors.ErrPatternTooLong):
		return fmt.Sprintf("Use at most %d characters", detectors.MaxPatternLength)
	case errors.Is(err, detectors.ErrPatternInvalid):
		return "This is not a valid RE2 pattern"
	case errors.Is(err, detectors.ErrPatternMatchesE):
		return "The pattern must not match empty text"
	case errors.Is(err, detectors.ErrWordsEmpty):
		return "Enter at least one word"
	case errors.Is(err, detectors.ErrWordsTooMany):
		return fmt.Sprintf("Use at most %d words", detectors.MaxWords)
	default:
		return fmt.Sprintf("Each word needs a letter or a number, and at most %d characters", detectors.MaxWordLength)
	}
}

// deriveID makes the detector ID of a name: CUSTOM_ and the upper case ASCII
// letters and digits of the name, with underscores between the words. It is
// empty when the name has none.
func deriveID(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToUpper(name) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			if gap && b.Len() > 0 {
				b.WriteByte('_')
			}
			gap = false
			b.WriteRune(r)
		} else {
			gap = true
		}
	}
	if b.Len() == 0 {
		return ""
	}
	id := "CUSTOM_" + b.String()
	if len(id) > 64 {
		id = strings.TrimRight(id[:64], "_")
	}
	if !customID.MatchString(id) {
		return ""
	}
	return id
}

// remove deletes a custom detector.
func (a *admin) remove(ctx context.Context, id uuid.UUID) error {
	detectorID, err := a.store.DeleteCustomDetector(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return fmt.Errorf("privacy: delete custom detector: %w", err)
	}
	a.classes.invalidate()
	a.record(ctx, "custom_detector_deleted", detectorID)
	return nil
}

// testRequest is a pattern or a word list and the text to try it on.
type testRequest struct {
	Pattern *string  `json:"pattern"`
	Words   []string `json:"words"`
	Sample  string   `json:"sample"`
}

type matchBody struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// test returns where a pattern or word list matches the sample, as byte offsets.
// Nothing is stored.
func (a *admin) test(ctx context.Context, in testRequest) ([]matchBody, error) {
	fields := validationError{}
	if len(in.Sample) > maxSample {
		fields["sample"] = fmt.Sprintf("Use at most %d characters", maxSample)
	}
	var d Detector
	var err error
	switch {
	case (in.Pattern == nil) == (len(in.Words) == 0):
		fields["pattern"] = "Send a pattern or a word list"
	case in.Pattern != nil:
		d, err = detectors.NewPattern("CUSTOM_TEST", *in.Pattern)
		if err != nil {
			fields["pattern"] = sourceMessage(err)
		}
	default:
		d, err = detectors.NewWords("CUSTOM_TEST", in.Words)
		if err != nil {
			fields["words"] = sourceMessage(err)
		}
	}
	if len(fields) > 0 {
		return nil, fields
	}
	spans, err := d.Detect(ctx, in.Sample)
	if err != nil {
		return nil, fmt.Errorf("privacy: test custom detector: %w", err)
	}
	out := make([]matchBody, 0, len(spans))
	for _, s := range spans {
		out = append(out, matchBody{s.Start, s.End})
	}
	return out, nil
}

// record writes an audit event with the detector ID only.
func (a *admin) record(ctx context.Context, action, id string) {
	if a.audit == nil {
		return
	}
	ev := audit.Event{Kind: audit.KindAdmin, Action: action, TargetType: "detector", TargetID: id}
	if who, ok := identity.AdminFrom(ctx); ok {
		ev.AdminID = &who.ID
	}
	a.audit.Write(ev)
}

// customDetector builds the detector of a stored custom detector.
func customDetector(row dbgen.CustomDetector) (Detector, error) {
	if row.Kind == "dictionary" {
		return detectors.NewWords(row.DetectorID, row.Words)
	}
	if row.Pattern == nil {
		return nil, detectors.ErrPatternEmpty
	}
	return detectors.NewPattern(row.DetectorID, *row.Pattern)
}
