package catalog

// Changes to providers, models and routes made through the admin API. Entities
// declared in weir.yaml are read only here (plan 5.2).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog/dbgen"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

const (
	maxSlugChars       = 100
	maxTextChars       = 200
	maxURLChars        = 2000
	maxKeyChars        = 4096
	maxRouteTimeoutMS  = 3_600_000
	maxRouteRetries    = 10
	defaultTimeoutMS   = 30_000
	defaultMaxRetries  = 2
	uniqueViolation    = "23505"
	foreignKeyViolated = "23503"
)

var (
	// Slugs and route names are sent by apps as the model name.
	slugPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_.:-]*$`)
	pricePattern = regexp.MustCompile(`^\d{1,6}(\.\d{1,6})?$`)
)

var (
	errNotFound = ErrNotFound
	errManaged  = errors.New("catalog: set in weir.yaml")
)

// validationError lists invalid fields without their values.
type validationError map[string]string

func (validationError) Error() string { return "catalog: invalid fields" }

// conflictError is a change that the current data does not allow. Message is
// fixed text, apart from names that the dashboard already shows.
type conflictError struct{ code, message string }

func (e conflictError) Error() string { return "catalog: " + e.code }

// postureView is the declared data policy of a provider.
type postureView struct {
	Location      string     `json:"location"`
	ZeroRetention string     `json:"zero_retention"`
	TrainingUse   string     `json:"training_use"`
	SourceURL     *string    `json:"source_url"`
	VerifiedAt    *time.Time `json:"verified_at"`
	VerifiedBy    *uuid.UUID `json:"verified_by"`
}

// providerView never holds the credential, only whether there is one.
type providerView struct {
	ID              uuid.UUID   `json:"id"`
	Slug            string      `json:"slug"`
	Kind            string      `json:"kind"`
	BaseURL         *string     `json:"base_url"`
	HasCredentials  bool        `json:"has_credentials"`
	Posture         postureView `json:"posture"`
	Health          string      `json:"health"`
	HealthCheckedAt *time.Time  `json:"health_checked_at"`
	HealthLatencyMS *int32      `json:"health_latency_ms"`
	Enabled         bool        `json:"enabled"`
	ManagedByFile   bool        `json:"managed_by_file"`
}

type postureInput struct {
	Location      *string                `json:"location"`
	ZeroRetention *string                `json:"zero_retention"`
	TrainingUse   *string                `json:"training_use"`
	SourceURL     httpx.Optional[string] `json:"source_url"`
	Verified      *bool                  `json:"verified"`
}

type newProvider struct {
	Slug    string        `json:"slug"`
	Kind    string        `json:"kind"`
	BaseURL *string       `json:"base_url"`
	APIKey  *string       `json:"api_key"`
	Posture *postureInput `json:"posture"`
}

type providerPatch struct {
	BaseURL httpx.Optional[string] `json:"base_url"`
	APIKey  *string                `json:"api_key"` // empty removes the key
	Posture *postureInput          `json:"posture"`
	Enabled *bool                  `json:"enabled"`
}

type providerTest struct {
	OK        bool    `json:"ok"`
	LatencyMS *int64  `json:"latency_ms"`
	Error     *string `json:"error"`
}

type modelView struct {
	ID              uuid.UUID `json:"id"`
	Slug            string    `json:"slug"`
	ProviderID      uuid.UUID `json:"provider_id"`
	ProviderModel   string    `json:"provider_model"`
	DisplayName     string    `json:"display_name"`
	MaxClass        string    `json:"max_class"`
	PriceInPerMTok  *string   `json:"price_in_per_mtok"`
	PriceOutPerMTok *string   `json:"price_out_per_mtok"`
	LatencyP95MS    *int      `json:"latency_p95_ms"` // nil: not measured yet
	Enabled         bool      `json:"enabled"`
	ManagedByFile   bool      `json:"managed_by_file"`
}

type newModel struct {
	Slug            string    `json:"slug"`
	ProviderID      uuid.UUID `json:"provider_id"`
	ProviderModel   string    `json:"provider_model"`
	DisplayName     string    `json:"display_name"`
	MaxClass        string    `json:"max_class"`
	PriceInPerMTok  *string   `json:"price_in_per_mtok"`
	PriceOutPerMTok *string   `json:"price_out_per_mtok"`
}

type modelPatch struct {
	ProviderModel   *string                `json:"provider_model"`
	DisplayName     *string                `json:"display_name"`
	MaxClass        *string                `json:"max_class"`
	PriceInPerMTok  httpx.Optional[string] `json:"price_in_per_mtok"`
	PriceOutPerMTok httpx.Optional[string] `json:"price_out_per_mtok"`
	Enabled         *bool                  `json:"enabled"`
}

type routeView struct {
	ID              uuid.UUID  `json:"id"`
	Name            string     `json:"name"`
	PrimaryModelID  uuid.UUID  `json:"primary_model_id"`
	FallbackModelID *uuid.UUID `json:"fallback_model_id"`
	TimeoutMS       int32      `json:"timeout_ms"`
	MaxRetries      int32      `json:"max_retries"`
	UsedBy          []string   `json:"used_by"`
	Requests24h     int        `json:"requests_24h"` // requests of the last 24 hours
	Enabled         bool       `json:"enabled"`
	ManagedByFile   bool       `json:"managed_by_file"`
}

type newRoute struct {
	Name            string     `json:"name"`
	PrimaryModelID  uuid.UUID  `json:"primary_model_id"`
	FallbackModelID *uuid.UUID `json:"fallback_model_id"`
	TimeoutMS       *int32     `json:"timeout_ms"`
	MaxRetries      *int32     `json:"max_retries"`
}

type routePatch struct {
	PrimaryModelID  *uuid.UUID                `json:"primary_model_id"`
	FallbackModelID httpx.Optional[uuid.UUID] `json:"fallback_model_id"`
	TimeoutMS       *int32                    `json:"timeout_ms"`
	MaxRetries      *int32                    `json:"max_retries"`
	Enabled         *bool                     `json:"enabled"`
}

func (s *service) queries() *dbgen.Queries { return dbgen.New(s.deps.DB.Pool) }

func (s *service) record(ctx context.Context, action, targetType string, targetID uuid.UUID) {
	if s.deps.Audit == nil {
		return
	}
	ev := audit.Event{Kind: audit.KindAdmin, Action: action, TargetType: targetType, TargetID: targetID.String()}
	if admin, ok := identity.AdminFrom(ctx); ok {
		ev.AdminID = &admin.ID
	}
	s.deps.Audit.Write(ev)
}

// dbError turns a missing row into errNotFound.
func dbError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	return err
}

func pgCode(err error) (code, table string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.TableName
	}
	return "", ""
}

// withFreeName runs create in a transaction, unless the other kind of entity
// already has the name. Resolve would pick the route and hide the model.
// weir.yaml is not checked here.
func (s *service) withFreeName(ctx context.Context, name string,
	taken func(*dbgen.Queries, context.Context, string) (bool, error), conflict conflictError,
	create func(*dbgen.Queries) error,
) error {
	return s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockName(ctx, name); err != nil {
			return err
		}
		exists, err := taken(q, ctx, name)
		if err != nil {
			return err
		}
		if exists {
			return conflict
		}
		return create(q)
	})
}

func checkSlug(value, field string, invalid validationError) {
	if len(value) > maxSlugChars || !slugPattern.MatchString(value) {
		invalid[field] = "Use up to 100 lowercase letters, numbers, underscores, dots, colons or dashes. " +
			"Start with a letter or number"
	}
}

func checkText(value, field string, invalid validationError) {
	if n := utf8.RuneCountInString(value); n == 0 || n > maxTextChars {
		invalid[field] = "Required, at most 200 characters"
	}
}

func oneOf(value, field, problem string, invalid validationError, allowed ...string) {
	for _, a := range allowed {
		if value == a {
			return
		}
	}
	invalid[field] = problem
}

func checkClass(value string, invalid validationError) {
	oneOf(value, "max_class", "Choose public, internal, confidential or restricted", invalid,
		"public", "internal", "confidential", "restricted")
}

// httpURL accepts an http or https address without sign in data, query or
// fragment, because addresses are shown in the dashboard.
func httpURL(value string) (*url.URL, bool) {
	u, err := url.Parse(value)
	if err != nil || len(value) > maxURLChars || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, false
	}
	return u, u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

// shownURL drops the parts of an address that may hold a credential. weir.yaml
// allows them.
func shownURL(value *string) *string {
	if value == nil {
		return nil
	}
	u, err := url.Parse(*value)
	if err != nil {
		return nil
	}
	u.User, u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery = nil, "", "", "", false
	out := u.String()
	return &out
}

func checkBaseURL(value *string, kind string, invalid validationError) {
	if value == nil {
		if kind == providers.KindOllama || kind == providers.KindOpenAICompatible {
			invalid["base_url"] = "Required for this provider"
		}
		return
	}
	if _, ok := httpURL(*value); !ok {
		invalid["base_url"] = "Enter an http or https address without a password or query"
	}
}

// checkKey rejects characters that cannot go into a request header.
func checkKey(key string, invalid validationError) {
	bad := func(r rune) bool { return r > unicode.MaxASCII || unicode.IsSpace(r) || unicode.IsControl(r) }
	if len(key) > maxKeyChars || strings.ContainsFunc(key, bad) {
		invalid["api_key"] = "The key has characters that are not allowed"
	}
}

func trimmed(value *string) *string {
	if value == nil {
		return nil
	}
	out := strings.TrimSpace(*value)
	if out == "" {
		return nil
	}
	return &out
}

// apply changes the posture of a row. A changed value is no longer verified.
func (in *postureInput) apply(p *dbgen.Provider, admin *uuid.UUID, now time.Time, invalid validationError) {
	if in == nil {
		return
	}
	location, retention, training, source := p.Location, p.ZeroRetention, p.TrainingUse, value(p.PostureSourceUrl)
	if in.Location != nil {
		p.Location = strings.TrimSpace(*in.Location)
		if utf8.RuneCountInString(p.Location) > maxTextChars {
			invalid["location"] = "At most 200 characters"
		}
	}
	if in.ZeroRetention != nil {
		p.ZeroRetention = dbgen.ZdrStatus(*in.ZeroRetention)
		oneOf(*in.ZeroRetention, "zero_retention", "Choose a value from the list", invalid,
			"not_set", "enabled", "not_available", "local_only")
	}
	if in.TrainingUse != nil {
		p.TrainingUse = dbgen.TriState(*in.TrainingUse)
		oneOf(*in.TrainingUse, "training_use", "Choose a value from the list", invalid, "yes", "no", "unknown")
	}
	if in.SourceURL.Set {
		p.PostureSourceUrl = trimmed(in.SourceURL.Value)
		if p.PostureSourceUrl != nil {
			// Shown as a link. Queries and fragments are common in policy pages.
			u, err := url.Parse(*p.PostureSourceUrl)
			if err != nil || len(*p.PostureSourceUrl) > maxURLChars ||
				(u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
				invalid["source_url"] = "Enter an http or https link"
			}
		}
	}
	changed := p.Location != location || p.ZeroRetention != retention || p.TrainingUse != training ||
		value(p.PostureSourceUrl) != source
	switch {
	case in.Verified != nil && *in.Verified:
		p.PostureVerifiedAt, p.PostureVerifiedBy = &now, admin
	case in.Verified != nil || changed:
		p.PostureVerifiedAt, p.PostureVerifiedBy = nil, nil
	}
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func adminID(ctx context.Context) *uuid.UUID {
	if admin, ok := identity.AdminFrom(ctx); ok {
		return &admin.ID
	}
	return nil
}

func toProvider(p dbgen.Provider) providerView {
	return providerView{
		ID: p.ID, Slug: p.Slug, Kind: string(p.Kind), BaseURL: shownURL(p.BaseUrl),
		HasCredentials: len(p.CredentialsEnc) > 0,
		Posture: postureView{
			Location: p.Location, ZeroRetention: string(p.ZeroRetention), TrainingUse: string(p.TrainingUse),
			SourceURL: p.PostureSourceUrl, VerifiedAt: p.PostureVerifiedAt, VerifiedBy: p.PostureVerifiedBy,
		},
		Health: string(p.Health), HealthCheckedAt: p.HealthCheckedAt, HealthLatencyMS: p.HealthLatencyMs,
		Enabled: p.Enabled, ManagedByFile: p.ManagedByFile,
	}
}

func (s *service) listProviders(ctx context.Context, page httpx.PageRequest) ([]providerView, error) {
	rows, err := s.queries().PageProviders(ctx, dbgen.PageProvidersParams{
		After: page.After, MaxRows: int32(page.Limit) + 1, //nolint:gosec // limit is at most 200
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: list providers: %w", err)
	}
	out := make([]providerView, len(rows))
	for i, row := range rows {
		out[i] = toProvider(row)
	}
	return out, nil
}

func (s *service) createProvider(ctx context.Context, in newProvider) (providerView, error) {
	invalid := validationError{}
	checkSlug(in.Slug, "slug", invalid)
	oneOf(in.Kind, "kind", "Choose a provider from the list", invalid,
		providers.KindOpenAI, providers.KindAnthropic, providers.KindOllama, providers.KindOpenAICompatible)
	row := dbgen.Provider{
		Kind: dbgen.ProviderKind(in.Kind), BaseUrl: trimmed(in.BaseURL),
		ZeroRetention: dbgen.ZdrStatusNotSet, TrainingUse: dbgen.TriStateUnknown,
	}
	checkBaseURL(row.BaseUrl, in.Kind, invalid)
	key := strings.TrimSpace(value(in.APIKey))
	checkKey(key, invalid)
	if key == "" && (in.Kind == providers.KindOpenAI || in.Kind == providers.KindAnthropic) {
		invalid["api_key"] = "Required for this provider"
	}
	in.Posture.apply(&row, adminID(ctx), s.deps.Clock.Now(), invalid)
	if len(invalid) > 0 {
		return providerView{}, invalid
	}
	if key != "" {
		row.CredentialsEnc = s.deps.Crypto.Encrypt([]byte(key))
	}
	id, err := uuid.NewV7()
	if err != nil {
		return providerView{}, fmt.Errorf("catalog: new id: %w", err)
	}
	row, err = s.queries().CreateProvider(ctx, dbgen.CreateProviderParams{
		ID: id, Slug: in.Slug, Kind: row.Kind, BaseUrl: row.BaseUrl, CredentialsEnc: row.CredentialsEnc,
		Location: row.Location, ZeroRetention: row.ZeroRetention, TrainingUse: row.TrainingUse,
		PostureSourceUrl: row.PostureSourceUrl, PostureVerifiedAt: row.PostureVerifiedAt,
		PostureVerifiedBy: row.PostureVerifiedBy,
	})
	if code, _ := pgCode(err); code == uniqueViolation {
		return providerView{}, conflictError{"name_taken", "This provider already exists"}
	}
	if err != nil {
		return providerView{}, fmt.Errorf("catalog: create provider: %w", err)
	}
	s.record(ctx, "provider_created", "provider", id)
	return toProvider(row), nil
}

// addProvider is createProvider for the admin API. An address that a provider of
// the same kind has already is refused, so the person picks that provider and
// adds a model to it. Other modules keep using createProvider, because an
// application may need a provider of its own with its own key.
func (s *service) addProvider(ctx context.Context, in newProvider) (providerView, error) {
	if address := trimmed(in.BaseURL); address != nil {
		taken, err := s.queries().ProviderAddressTaken(ctx, dbgen.ProviderAddressTakenParams{
			Kind: dbgen.ProviderKind(in.Kind), BaseUrl: *address,
		})
		if err != nil {
			return providerView{}, fmt.Errorf("catalog: check address: %w", err)
		}
		if taken {
			return providerView{}, validationError{"base_url": "A provider with this address exists. Choose it from the list"}
		}
	}
	return s.createProvider(ctx, in)
}

// copyProvider makes a provider with the settings and the encrypted credential of
// another one. The credential is copied as it is and never decrypted. The posture
// is not marked as verified.
func (s *service) copyProvider(ctx context.Context, id uuid.UUID, slug string) (providerView, error) {
	invalid := validationError{}
	checkSlug(slug, "slug", invalid)
	if len(invalid) > 0 {
		return providerView{}, invalid
	}
	src, err := s.queries().GetProvider(ctx, id)
	if err != nil {
		return providerView{}, dbError(err)
	}
	newID, err := uuid.NewV7()
	if err != nil {
		return providerView{}, fmt.Errorf("catalog: new id: %w", err)
	}
	row, err := s.queries().CreateProvider(ctx, dbgen.CreateProviderParams{
		ID: newID, Slug: slug, Kind: src.Kind, BaseUrl: src.BaseUrl, CredentialsEnc: src.CredentialsEnc,
		Location: src.Location, ZeroRetention: src.ZeroRetention, TrainingUse: src.TrainingUse,
		PostureSourceUrl: src.PostureSourceUrl,
	})
	if code, _ := pgCode(err); code == uniqueViolation {
		return providerView{}, conflictError{"name_taken", "This provider already exists"}
	}
	if err != nil {
		return providerView{}, fmt.Errorf("catalog: copy provider: %w", err)
	}
	s.record(ctx, "provider_created", "provider", newID)
	return toProvider(row), nil
}

func (s *service) updateProvider(ctx context.Context, id uuid.UUID, patch providerPatch) (providerView, error) {
	var row dbgen.Provider
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		current, err := q.LockProvider(ctx, id)
		if err != nil {
			return dbError(err)
		}
		if current.ManagedByFile {
			return errManaged
		}
		next, invalid := current, validationError{}
		if patch.BaseURL.Set {
			next.BaseUrl = trimmed(patch.BaseURL.Value)
			checkBaseURL(next.BaseUrl, string(next.Kind), invalid)
		}
		if patch.APIKey != nil {
			key := strings.TrimSpace(*patch.APIKey)
			checkKey(key, invalid)
			next.CredentialsEnc = nil
			if key != "" {
				next.CredentialsEnc = s.deps.Crypto.Encrypt([]byte(key))
			} else if next.Kind == dbgen.ProviderKindOpenai || next.Kind == dbgen.ProviderKindAnthropic {
				invalid["api_key"] = "Required for this provider"
			}
		} else if len(current.CredentialsEnc) > 0 && value(next.BaseUrl) != value(current.BaseUrl) {
			// A stored key is never sent to an address it was not entered for.
			invalid["api_key"] = "Enter the key again to change the address"
		}
		patch.Posture.apply(&next, adminID(ctx), s.deps.Clock.Now(), invalid)
		if patch.Enabled != nil {
			next.Enabled = *patch.Enabled
		}
		if len(invalid) > 0 {
			return invalid
		}
		row, err = q.UpdateProvider(ctx, dbgen.UpdateProviderParams{
			ID: id, BaseUrl: next.BaseUrl, CredentialsEnc: next.CredentialsEnc, Location: next.Location,
			ZeroRetention: next.ZeroRetention, TrainingUse: next.TrainingUse, PostureSourceUrl: next.PostureSourceUrl,
			PostureVerifiedAt: next.PostureVerifiedAt, PostureVerifiedBy: next.PostureVerifiedBy, Enabled: next.Enabled,
		})
		return err
	})
	if err != nil {
		return providerView{}, err
	}
	s.record(ctx, "provider_updated", "provider", id)
	return toProvider(row), nil
}

func (s *service) deleteProvider(ctx context.Context, id uuid.UUID) error {
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		current, err := q.LockProvider(ctx, id)
		if err != nil {
			return dbError(err)
		}
		if current.ManagedByFile {
			return errManaged
		}
		return q.DeleteProvider(ctx, id)
	})
	if code, _ := pgCode(err); code == foreignKeyViolated {
		return conflictError{"in_use", "Models use this provider. Delete them first or turn the provider off"}
	}
	if err != nil {
		return err
	}
	s.record(ctx, "provider_deleted", "provider", id)
	if s.alerts != nil {
		// The provider is gone, so the health check can no longer close them.
		if err := s.alerts.ResolveAlerts(ctx, alertDown, id); err != nil {
			s.deps.Logger.WarnContext(ctx, "resolve alerts of deleted provider", slog.Any("error", err))
		}
	}
	return nil
}

// testProvider asks the provider for its models. The answer never carries the
// error of the call, which can quote the address or the response.
func (s *service) testProvider(ctx context.Context, id uuid.UUID) (providerTest, error) {
	row, err := s.queries().GetProvider(ctx, id)
	if err != nil {
		return providerTest{}, dbError(err)
	}
	failed := func(message string) (providerTest, error) {
		return providerTest{Error: &message}, nil
	}
	adapter, err := s.adapter(row)
	if err != nil {
		return failed("The connection settings could not be read")
	}
	callCtx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	latency, err := adapter.Health(callCtx)
	var upstream *providers.UpstreamError
	switch {
	case err == nil:
		millis := latency.Milliseconds()
		return providerTest{OK: true, LatencyMS: &millis}, nil
	case errors.As(err, &upstream) && (upstream.Status == 401 || upstream.Status == 403):
		return failed("The provider rejected the key")
	case errors.As(err, &upstream):
		return failed(fmt.Sprintf("The provider answered with status %d", upstream.Status))
	case errors.Is(callCtx.Err(), context.DeadlineExceeded):
		return failed("The provider did not answer in time")
	case errors.Is(err, providers.ErrInvalidResponse):
		return failed("The provider sent an answer that could not be read")
	}
	return failed("Could not reach the provider. Check the address")
}

func priceString(d *decimal.Decimal) *string {
	if d == nil {
		return nil
	}
	out := d.String()
	return &out
}

func parsePrice(value *string, field string, invalid validationError) *decimal.Decimal {
	v := trimmed(value)
	if v == nil {
		return nil
	}
	if !pricePattern.MatchString(*v) {
		invalid[field] = "Enter an amount such as 3.00"
		return nil
	}
	d, err := decimal.NewFromString(*v)
	if err != nil {
		invalid[field] = "Enter an amount such as 3.00"
		return nil
	}
	return &d
}

func toModel(m dbgen.Model) modelView {
	return modelView{
		ID: m.ID, Slug: m.Slug, ProviderID: m.ProviderID, ProviderModel: m.ProviderModel, DisplayName: m.DisplayName,
		MaxClass: string(m.MaxClass), PriceInPerMTok: priceString(m.PriceInPerMtok),
		PriceOutPerMTok: priceString(m.PriceOutPerMtok), Enabled: m.Enabled, ManagedByFile: m.ManagedByFile,
	}
}

func (s *service) listModels(ctx context.Context, page httpx.PageRequest) ([]modelView, error) {
	rows, err := s.queries().PageModels(ctx, dbgen.PageModelsParams{
		After: page.After, MaxRows: int32(page.Limit) + 1, //nolint:gosec // limit is at most 200
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: list models: %w", err)
	}
	latency := s.modelLatency(ctx)
	out := make([]modelView, len(rows))
	for i, row := range rows {
		out[i] = toModel(row)
		out[i].LatencyP95MS = latency(row.ID)
	}
	return out, nil
}

// modelLatency reads the p95 latency per model. A failure is logged and leaves
// every figure empty.
func (s *service) modelLatency(ctx context.Context) func(uuid.UUID) *int {
	var byModel map[uuid.UUID]int32
	if s.traffic != nil {
		var err error
		if byModel, err = s.traffic.ModelLatencyP95(ctx); err != nil {
			s.deps.Logger.WarnContext(ctx, "read model latency", slog.Any("error", err))
		}
	}
	return func(id uuid.UUID) *int {
		ms, ok := byModel[id]
		if !ok {
			return nil
		}
		v := int(ms)
		return &v
	}
}

// routeRequests reads the requests per route name. A failure is logged and
// leaves every count at zero.
func (s *service) routeRequests(ctx context.Context) map[string]int64 {
	if s.traffic == nil {
		return nil
	}
	counts, err := s.traffic.RouteRequests(ctx)
	if err != nil {
		s.deps.Logger.WarnContext(ctx, "read route requests", slog.Any("error", err))
		return nil
	}
	return counts
}

func (s *service) createModel(ctx context.Context, in newModel) (modelView, error) {
	invalid := validationError{}
	checkSlug(in.Slug, "slug", invalid)
	in.ProviderModel, in.DisplayName = strings.TrimSpace(in.ProviderModel), strings.TrimSpace(in.DisplayName)
	checkText(in.ProviderModel, "provider_model", invalid)
	checkText(in.DisplayName, "display_name", invalid)
	checkClass(in.MaxClass, invalid)
	priceIn := parsePrice(in.PriceInPerMTok, "price_in_per_mtok", invalid)
	priceOut := parsePrice(in.PriceOutPerMTok, "price_out_per_mtok", invalid)
	if len(invalid) > 0 {
		return modelView{}, invalid
	}
	id, err := uuid.NewV7()
	if err != nil {
		return modelView{}, fmt.Errorf("catalog: new id: %w", err)
	}
	var row dbgen.Model
	err = s.withFreeName(ctx, in.Slug, (*dbgen.Queries).RouteNameExists,
		conflictError{"name_taken", "A route already uses this ID"},
		func(q *dbgen.Queries) (err error) {
			row, err = q.CreateModel(ctx, dbgen.CreateModelParams{
				ID: id, Slug: in.Slug, ProviderID: in.ProviderID, ProviderModel: in.ProviderModel,
				DisplayName: in.DisplayName, MaxClass: dbgen.DataClass(in.MaxClass),
				PriceInPerMtok: priceIn, PriceOutPerMtok: priceOut,
			})
			return err
		})
	switch code, _ := pgCode(err); {
	case code == uniqueViolation:
		return modelView{}, conflictError{"name_taken", "A model with this ID already exists"}
	case code == foreignKeyViolated:
		return modelView{}, validationError{"provider_id": "Choose a provider"}
	case err != nil:
		return modelView{}, fmt.Errorf("catalog: create model: %w", err)
	}
	s.record(ctx, "model_created", "model", id)
	return toModel(row), nil
}

func (s *service) updateModel(ctx context.Context, id uuid.UUID, patch modelPatch) (modelView, error) {
	var row dbgen.Model
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		next, err := q.LockModel(ctx, id)
		if err != nil {
			return dbError(err)
		}
		if next.ManagedByFile {
			return errManaged
		}
		invalid := validationError{}
		if patch.ProviderModel != nil {
			next.ProviderModel = strings.TrimSpace(*patch.ProviderModel)
			checkText(next.ProviderModel, "provider_model", invalid)
		}
		if patch.DisplayName != nil {
			next.DisplayName = strings.TrimSpace(*patch.DisplayName)
			checkText(next.DisplayName, "display_name", invalid)
		}
		if patch.MaxClass != nil {
			next.MaxClass = dbgen.DataClass(*patch.MaxClass)
			checkClass(*patch.MaxClass, invalid)
		}
		if patch.PriceInPerMTok.Set {
			next.PriceInPerMtok = parsePrice(patch.PriceInPerMTok.Value, "price_in_per_mtok", invalid)
		}
		if patch.PriceOutPerMTok.Set {
			next.PriceOutPerMtok = parsePrice(patch.PriceOutPerMTok.Value, "price_out_per_mtok", invalid)
		}
		if patch.Enabled != nil {
			next.Enabled = *patch.Enabled
		}
		if len(invalid) > 0 {
			return invalid
		}
		row, err = q.UpdateModel(ctx, dbgen.UpdateModelParams{
			ID: id, ProviderModel: next.ProviderModel, DisplayName: next.DisplayName, MaxClass: next.MaxClass,
			PriceInPerMtok: next.PriceInPerMtok, PriceOutPerMtok: next.PriceOutPerMtok, Enabled: next.Enabled,
		})
		return err
	})
	if err != nil {
		return modelView{}, err
	}
	s.record(ctx, "model_updated", "model", id)
	view := toModel(row)
	view.LatencyP95MS = s.modelLatency(ctx)(id)
	return view, nil
}

func (s *service) deleteModel(ctx context.Context, id uuid.UUID) error {
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		current, err := q.LockModel(ctx, id)
		if err != nil {
			return dbError(err)
		}
		if current.ManagedByFile {
			return errManaged
		}
		return q.DeleteModel(ctx, id)
	})
	if code, table := pgCode(err); code == foreignKeyViolated {
		if table == "routes" {
			return conflictError{"in_use", "A route uses this model. Change the route first"}
		}
		return conflictError{"in_use", "This model has usage history. Turn it off instead"}
	}
	if err != nil {
		return err
	}
	s.record(ctx, "model_deleted", "model", id)
	return nil
}

func toRoute(r dbgen.Route, users map[uuid.UUID][]string) routeView {
	usedBy := users[r.ID]
	if usedBy == nil {
		usedBy = []string{}
	}
	return routeView{
		ID: r.ID, Name: r.Name, PrimaryModelID: r.PrimaryModelID, FallbackModelID: r.FallbackModelID,
		TimeoutMS: r.TimeoutMs, MaxRetries: r.MaxRetries, UsedBy: usedBy,
		Enabled: r.Enabled, ManagedByFile: r.ManagedByFile,
	}
}

func (s *service) routeUsers(ctx context.Context) (map[uuid.UUID][]string, error) {
	if s.apps == nil {
		return nil, nil
	}
	users, err := s.apps.DefaultRouteUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("catalog: route users: %w", err)
	}
	return users, nil
}

func (s *service) listRoutes(ctx context.Context, page httpx.PageRequest) ([]routeView, error) {
	rows, err := s.queries().PageRoutes(ctx, dbgen.PageRoutesParams{
		After: page.After, MaxRows: int32(page.Limit) + 1, //nolint:gosec // limit is at most 200
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: list routes: %w", err)
	}
	users, err := s.routeUsers(ctx)
	if err != nil {
		return nil, err
	}
	counts := s.routeRequests(ctx)
	out := make([]routeView, len(rows))
	for i, row := range rows {
		out[i] = toRoute(row, users)
		out[i].Requests24h = int(counts[row.Name])
	}
	return out, nil
}

// checkRoute validates the values of a route, including that its models exist.
func checkRoute(ctx context.Context, q *dbgen.Queries, r dbgen.Route) error {
	invalid := validationError{}
	if r.TimeoutMs < 1 || r.TimeoutMs > maxRouteTimeoutMS {
		invalid["timeout_ms"] = "Enter from 1 millisecond to 1 hour"
	}
	if r.MaxRetries < 0 || r.MaxRetries > maxRouteRetries {
		invalid["max_retries"] = "Enter a number from 0 to 10"
	}
	exists := func(id uuid.UUID, field string) error {
		_, err := q.GetModel(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			invalid[field] = "Choose a model"
			return nil
		}
		return err
	}
	if err := exists(r.PrimaryModelID, "primary_model_id"); err != nil {
		return err
	}
	if r.FallbackModelID != nil {
		if *r.FallbackModelID == r.PrimaryModelID {
			invalid["fallback_model_id"] = "Choose a model other than the primary"
		} else if err := exists(*r.FallbackModelID, "fallback_model_id"); err != nil {
			return err
		}
	}
	if len(invalid) > 0 {
		return invalid
	}
	return nil
}

func (s *service) createRoute(ctx context.Context, in newRoute) (routeView, error) {
	invalid := validationError{}
	checkSlug(in.Name, "name", invalid)
	if len(invalid) > 0 {
		return routeView{}, invalid
	}
	route := dbgen.Route{
		PrimaryModelID: in.PrimaryModelID, FallbackModelID: in.FallbackModelID,
		TimeoutMs: defaultTimeoutMS, MaxRetries: defaultMaxRetries,
	}
	if in.TimeoutMS != nil {
		route.TimeoutMs = *in.TimeoutMS
	}
	if in.MaxRetries != nil {
		route.MaxRetries = *in.MaxRetries
	}
	if err := checkRoute(ctx, s.queries(), route); err != nil {
		return routeView{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return routeView{}, fmt.Errorf("catalog: new id: %w", err)
	}
	var row dbgen.Route
	err = s.withFreeName(ctx, in.Name, (*dbgen.Queries).ModelSlugExists,
		conflictError{"name_taken", "A model already uses this name"},
		func(q *dbgen.Queries) (err error) {
			row, err = q.CreateRoute(ctx, dbgen.CreateRouteParams{
				ID: id, Name: in.Name, PrimaryModelID: route.PrimaryModelID, FallbackModelID: route.FallbackModelID,
				TimeoutMs: route.TimeoutMs, MaxRetries: route.MaxRetries,
			})
			return err
		})
	if code, _ := pgCode(err); code == uniqueViolation {
		return routeView{}, conflictError{"name_taken", "A route with this name already exists"}
	}
	if err != nil {
		return routeView{}, fmt.Errorf("catalog: create route: %w", err)
	}
	s.record(ctx, "route_created", "route", id)
	return toRoute(row, nil), nil
}

func (s *service) updateRoute(ctx context.Context, id uuid.UUID, patch routePatch) (routeView, error) {
	var row dbgen.Route
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		next, err := q.LockRoute(ctx, id)
		if err != nil {
			return dbError(err)
		}
		if next.ManagedByFile {
			return errManaged
		}
		if patch.PrimaryModelID != nil {
			next.PrimaryModelID = *patch.PrimaryModelID
		}
		if patch.FallbackModelID.Set {
			next.FallbackModelID = patch.FallbackModelID.Value
		}
		if patch.TimeoutMS != nil {
			next.TimeoutMs = *patch.TimeoutMS
		}
		if patch.MaxRetries != nil {
			next.MaxRetries = *patch.MaxRetries
		}
		if patch.Enabled != nil {
			next.Enabled = *patch.Enabled
		}
		if err := checkRoute(ctx, q, next); err != nil {
			return err
		}
		row, err = q.UpdateRoute(ctx, dbgen.UpdateRouteParams{
			ID: id, PrimaryModelID: next.PrimaryModelID, FallbackModelID: next.FallbackModelID,
			TimeoutMs: next.TimeoutMs, MaxRetries: next.MaxRetries, Enabled: next.Enabled,
		})
		return err
	})
	if err != nil {
		return routeView{}, err
	}
	s.record(ctx, "route_updated", "route", id)
	users, err := s.routeUsers(ctx)
	if err != nil {
		return routeView{}, err
	}
	view := toRoute(row, users)
	view.Requests24h = int(s.routeRequests(ctx)[row.Name])
	return view, nil
}

func (s *service) deleteRoute(ctx context.Context, id uuid.UUID) error {
	// Read first, so that a route that stays is not touched.
	users, err := s.routeUsers(ctx)
	if err != nil {
		return err
	}
	inUse := conflictError{"in_use", "An application uses this route. Change the application first"}
	err = s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		current, err := q.LockRoute(ctx, id)
		if err != nil {
			return dbError(err)
		}
		if current.ManagedByFile {
			return errManaged
		}
		if len(users[id]) > 0 {
			return inUse
		}
		return nil
	})
	if err != nil {
		return err
	}
	if s.apps != nil {
		if err := s.apps.ReleaseDefaultRoute(ctx, id); err != nil {
			return fmt.Errorf("catalog: release route: %w", err)
		}
	}
	err = s.queries().DeleteRoute(ctx, id)
	if code, _ := pgCode(err); code == foreignKeyViolated {
		return inUse
	}
	if err != nil {
		return fmt.Errorf("catalog: delete route: %w", err)
	}
	s.record(ctx, "route_deleted", "route", id)
	return nil
}
