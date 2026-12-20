package apps

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/egiwibowo13/weir/internal/modules/apps/dbgen"
	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

const (
	keyRandomChars   = 32
	keyPrefixChars   = 12
	tokenSecretBytes = 32
	maxNameChars     = 100
	maxLimitValue    = 1_000_000_000
	maxTags          = 10
	maxTagChars      = 64

	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
)

var (
	errNotFound  = errors.New("apps: not found")
	errNameTaken = errors.New("apps: an application with this name already exists")
)

// validationError lists invalid fields without their values.
type validationError map[string]string

func (validationError) Error() string { return "apps: invalid fields" }

type service struct {
	deps    Deps
	cleaner Cleaner // nil: nothing to clean

	mu         sync.Mutex
	entries    map[[32]byte]entry
	generation uint64
	touched    map[[16]byte]time.Time
}

// Application is an app that calls models through Weir.
type Application struct {
	ID             uuid.UUID         `json:"id"`
	ProjectID      uuid.UUID         `json:"project_id"`
	Name           string            `json:"name"`
	Mode           string            `json:"mode"`
	DefaultRouteID *uuid.UUID        `json:"default_route_id"`
	RPMLimit       *int32            `json:"rpm_limit"`
	TPMLimit       *int32            `json:"tpm_limit"`
	Tags           map[string]string `json:"tags"`
	KeyCount       int32             `json:"key_count"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// APIKey describes a key without its secret.
type APIKey struct {
	ID            uuid.UUID  `json:"id"`
	ApplicationID uuid.UUID  `json:"application_id"`
	Name          string     `json:"name"`
	Kind          string     `json:"kind"`
	Prefix        string     `json:"prefix"`
	Last4         string     `json:"last4"`
	RPMLimit      *int32     `json:"rpm_limit"`
	ExpiresAt     *time.Time `json:"expires_at"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	RevokedAt     *time.Time `json:"revoked_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

// createdKey is the only response that ever contains the key itself.
type createdKey struct {
	APIKey
	Key string `json:"key"`
}

type newApplication struct {
	Name           string            `json:"name"`
	Mode           string            `json:"mode"`
	DefaultRouteID *uuid.UUID        `json:"default_route_id"`
	RPMLimit       *int32            `json:"rpm_limit"`
	TPMLimit       *int32            `json:"tpm_limit"`
	Tags           map[string]string `json:"tags"`
}

type applicationPatch struct {
	Name           httpx.Optional[string]            `json:"name"`
	Mode           httpx.Optional[string]            `json:"mode"`
	DefaultRouteID httpx.Optional[uuid.UUID]         `json:"default_route_id"`
	RPMLimit       httpx.Optional[int32]             `json:"rpm_limit"`
	TPMLimit       httpx.Optional[int32]             `json:"tpm_limit"`
	Tags           httpx.Optional[map[string]string] `json:"tags"`
}

type newKey struct {
	Name      string     `json:"name"`
	Kind      string     `json:"kind"`
	RPMLimit  *int32     `json:"rpm_limit"`
	ExpiresAt *time.Time `json:"expires_at"`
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

func checkName(name string, invalid validationError) {
	if n := utf8.RuneCountInString(name); n == 0 || n > maxNameChars {
		invalid["name"] = "Required, at most 100 characters"
	}
}

func checkLimit(limit *int32, field string, invalid validationError) {
	if limit != nil && (*limit < 1 || *limit > maxLimitValue) {
		invalid[field] = "Must be a positive number"
	}
}

func (a newApplication) validate() error {
	invalid := validationError{}
	checkName(a.Name, invalid)
	switch a.Mode {
	case "monitor", "balanced", "strict":
	default:
		invalid["mode"] = "Choose monitor, balanced or strict"
	}
	checkLimit(a.RPMLimit, "rpm_limit", invalid)
	checkLimit(a.TPMLimit, "tpm_limit", invalid)
	if len(a.Tags) > maxTags {
		invalid["tags"] = "At most 10 tags"
	}
	for k, v := range a.Tags {
		if k == "" || utf8.RuneCountInString(k) > maxTagChars || utf8.RuneCountInString(v) > maxTagChars {
			invalid["tags"] = "Names and values have at most 64 characters"
		}
	}
	if len(invalid) > 0 {
		return invalid
	}
	return nil
}

// dbError turns constraint violations into errors the client can fix.
func dbError(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return errNotFound
	case errors.As(err, &pgErr) && pgErr.Code == uniqueViolation:
		return errNameTaken
	case errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation:
		return validationError{"default_route_id": "Unknown route"}
	}
	return err
}

func toApplication(row dbgen.Application, keyCount int32) (Application, error) {
	tags := map[string]string{}
	if err := json.Unmarshal(row.Tags, &tags); err != nil {
		return Application{}, fmt.Errorf("apps: decode tags: %w", err)
	}
	return Application{
		ID: row.ID, ProjectID: row.ProjectID, Name: row.Name, Mode: string(row.Mode),
		DefaultRouteID: row.DefaultRouteID, RPMLimit: row.RpmLimit, TPMLimit: row.TpmLimit, Tags: tags,
		KeyCount: keyCount, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, nil
}

func toKey(row dbgen.ApiKey) APIKey {
	return APIKey{
		ID: row.ID, ApplicationID: row.ApplicationID, Name: row.Name, Kind: string(row.Kind), Prefix: row.Prefix,
		Last4: row.Last4, RPMLimit: row.RpmLimit, ExpiresAt: row.ExpiresAt, LastUsedAt: row.LastUsedAt,
		RevokedAt: row.RevokedAt, CreatedAt: row.CreatedAt,
	}
}

func encodeTags(tags map[string]string) ([]byte, error) {
	if tags == nil {
		tags = map[string]string{}
	}
	encoded, err := json.Marshal(tags)
	if err != nil {
		return nil, fmt.Errorf("apps: encode tags: %w", err)
	}
	return encoded, nil
}

func (s *service) createApplication(ctx context.Context, in newApplication) (Application, error) {
	in.Name = strings.TrimSpace(in.Name)
	if err := in.validate(); err != nil {
		return Application{}, err
	}
	projectID, err := s.deps.Projects.DefaultProjectID(ctx)
	if err != nil {
		return Application{}, fmt.Errorf("apps: default project: %w", err)
	}
	tags, err := encodeTags(in.Tags)
	if err != nil {
		return Application{}, err
	}
	secret := make([]byte, tokenSecretBytes)
	_, _ = rand.Read(secret) // never fails, it crashes the program instead
	id, err := uuid.NewV7()
	if err != nil {
		return Application{}, fmt.Errorf("apps: new id: %w", err)
	}
	row, err := s.queries().CreateApplication(ctx, dbgen.CreateApplicationParams{
		ID: id, ProjectID: projectID, Name: in.Name, Mode: dbgen.PrivacyMode(in.Mode),
		DefaultRouteID: in.DefaultRouteID, RpmLimit: in.RPMLimit, TpmLimit: in.TPMLimit, Tags: tags,
		TokenSecretEnc: s.deps.Crypto.Encrypt(secret),
	})
	if err != nil {
		return Application{}, dbError(err)
	}
	s.record(ctx, "application_created", "application", id)
	return toApplication(row, 0)
}

func (s *service) getApplication(ctx context.Context, id uuid.UUID) (Application, error) {
	row, err := s.queries().GetApplication(ctx, id)
	if err != nil {
		return Application{}, dbError(err)
	}
	count, err := s.queries().CountActiveKeys(ctx, id)
	if err != nil {
		return Application{}, fmt.Errorf("apps: count keys: %w", err)
	}
	return toApplication(row, count)
}

func (s *service) listApplications(ctx context.Context, page httpx.PageRequest) ([]Application, error) {
	rows, err := s.queries().ListApplications(ctx, dbgen.ListApplicationsParams{
		After: page.After, MaxRows: int32(page.Limit) + 1, //nolint:gosec // limit is at most 200
	})
	if err != nil {
		return nil, fmt.Errorf("apps: list: %w", err)
	}
	out := make([]Application, 0, len(rows))
	for _, row := range rows {
		app, err := toApplication(row.Application, row.KeyCount)
		if err != nil {
			return nil, err
		}
		out = append(out, app)
	}
	return out, nil
}

func (s *service) updateApplication(ctx context.Context, id uuid.UUID, patch applicationPatch) (Application, error) {
	var keyIDs []uuid.UUID
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		row, err := q.LockApplication(ctx, id)
		if err != nil {
			return err
		}
		current, err := toApplication(row, 0)
		if err != nil {
			return err
		}
		next := newApplication{
			Name: current.Name, Mode: current.Mode, DefaultRouteID: current.DefaultRouteID,
			RPMLimit: current.RPMLimit, TPMLimit: current.TPMLimit, Tags: current.Tags,
		}
		if patch.Name.Set {
			next.Name = ""
			if patch.Name.Value != nil {
				next.Name = strings.TrimSpace(*patch.Name.Value)
			}
		}
		if patch.Mode.Set {
			next.Mode = ""
			if patch.Mode.Value != nil {
				next.Mode = *patch.Mode.Value
			}
		}
		if patch.DefaultRouteID.Set {
			next.DefaultRouteID = patch.DefaultRouteID.Value
		}
		if patch.RPMLimit.Set {
			next.RPMLimit = patch.RPMLimit.Value
		}
		if patch.TPMLimit.Set {
			next.TPMLimit = patch.TPMLimit.Value
		}
		if patch.Tags.Set {
			next.Tags = nil
			if patch.Tags.Value != nil {
				next.Tags = *patch.Tags.Value
			}
		}
		if err := next.validate(); err != nil {
			return err
		}
		tags, err := encodeTags(next.Tags)
		if err != nil {
			return err
		}
		if _, err := q.UpdateApplication(ctx, dbgen.UpdateApplicationParams{
			ID: id, Name: next.Name, Mode: dbgen.PrivacyMode(next.Mode), DefaultRouteID: next.DefaultRouteID,
			RpmLimit: next.RPMLimit, TpmLimit: next.TPMLimit, Tags: tags, UpdatedAt: s.deps.Clock.Now(),
		}); err != nil {
			return err
		}
		keyIDs, err = q.ListKeyIDs(ctx, id)
		return err
	})
	if err != nil {
		return Application{}, dbError(err)
	}
	// Changes such as the privacy mode apply to the next request.
	s.invalidate(ctx, keyIDs...)
	s.record(ctx, "application_updated", "application", id)
	return s.getApplication(ctx, id)
}

// deleteApplication hides the application and revokes its keys. Rows stay, so
// usage and audit history keep their references.
func (s *service) deleteApplication(ctx context.Context, id uuid.UUID) error {
	var keyIDs []uuid.UUID
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if _, err := q.LockApplication(ctx, id); err != nil {
			return err
		}
		now := s.deps.Clock.Now()
		if err := q.SoftDeleteApplication(ctx, dbgen.SoftDeleteApplicationParams{ID: id, Now: now}); err != nil {
			return err
		}
		var err error
		keyIDs, err = q.RevokeApplicationKeys(ctx, dbgen.RevokeApplicationKeysParams{ApplicationID: id, Now: now})
		return err
	})
	if err != nil {
		return dbError(err)
	}
	s.invalidate(ctx, keyIDs...)
	s.record(ctx, "application_deleted", "application", id)
	return nil
}

func (s *service) createKey(ctx context.Context, applicationID uuid.UUID, in newKey) (createdKey, error) {
	in.Name = strings.TrimSpace(in.Name)
	invalid := validationError{}
	checkName(in.Name, invalid)
	if in.Kind != "live" && in.Kind != "test" {
		invalid["kind"] = "Choose live or test"
	}
	checkLimit(in.RPMLimit, "rpm_limit", invalid)
	if in.ExpiresAt != nil && !in.ExpiresAt.After(s.deps.Clock.Now()) {
		invalid["expires_at"] = "Must be in the future"
	}
	if len(invalid) > 0 {
		return createdKey{}, invalid
	}

	secret := crypto.RandomToken("wr_"+in.Kind+"_", keyRandomChars)
	hash := sha256.Sum256([]byte(secret))
	id, err := uuid.NewV7()
	if err != nil {
		return createdKey{}, fmt.Errorf("apps: new id: %w", err)
	}
	var createdBy *uuid.UUID
	if admin, ok := identity.AdminFrom(ctx); ok {
		createdBy = &admin.ID
	}
	var row dbgen.ApiKey
	err = s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		// The lock keeps a key from being added while the application is deleted.
		if _, err := q.LockApplication(ctx, applicationID); err != nil {
			return err
		}
		row, err = q.CreateAPIKey(ctx, dbgen.CreateAPIKeyParams{
			ID: id, ApplicationID: applicationID, Name: in.Name, Kind: dbgen.KeyKind(in.Kind),
			Prefix: secret[:keyPrefixChars], Last4: secret[len(secret)-4:], KeyHash: hash[:],
			RpmLimit: in.RPMLimit, ExpiresAt: in.ExpiresAt, CreatedBy: createdBy,
		})
		return err
	})
	if err != nil {
		return createdKey{}, dbError(err)
	}
	s.record(ctx, "api_key_created", "api_key", id)
	return createdKey{APIKey: toKey(row), Key: secret}, nil
}

func (s *service) listKeys(ctx context.Context, applicationID uuid.UUID, page httpx.PageRequest) ([]APIKey, error) {
	if _, err := s.queries().GetApplication(ctx, applicationID); err != nil {
		return nil, dbError(err)
	}
	rows, err := s.queries().ListAPIKeys(ctx, dbgen.ListAPIKeysParams{
		ApplicationID: applicationID, After: page.After, MaxRows: int32(page.Limit) + 1, //nolint:gosec // limit is at most 200
	})
	if err != nil {
		return nil, fmt.Errorf("apps: list keys: %w", err)
	}
	out := make([]APIKey, 0, len(rows))
	for _, row := range rows {
		out = append(out, toKey(row))
	}
	return out, nil
}

// revokeKey is safe to repeat.
func (s *service) revokeKey(ctx context.Context, id uuid.UUID) (APIKey, error) {
	changed, err := s.queries().RevokeAPIKey(ctx, dbgen.RevokeAPIKeyParams{ID: id, Now: s.deps.Clock.Now()})
	if err != nil {
		return APIKey{}, fmt.Errorf("apps: revoke: %w", err)
	}
	row, err := s.queries().GetAPIKey(ctx, id)
	if err != nil {
		return APIKey{}, dbError(err)
	}
	s.invalidate(ctx, id)
	if changed > 0 {
		s.record(ctx, "api_key_revoked", "api_key", id)
	}
	return toKey(row), nil
}
