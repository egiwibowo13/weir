package policy

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/modules/policy/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/cache"
)

var (
	errNoVersion       = errors.New("policy: unknown version")
	errVersionConflict = errors.New("policy: version number taken")
	errNoAdmin         = errors.New("policy: no admin in context")
)

// uniqueViolation is the Postgres code for a duplicate key.
const uniqueViolation = "23505"

// versionSummary is one row of the history. The text is read per version.
type versionSummary struct {
	Version     int        `json:"version"`
	Status      string     `json:"status"`
	Note        string     `json:"note"`
	PublishedBy *string    `json:"published_by"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type publishBody struct {
	Note string `json:"note"`
}

type rollbackBody struct {
	Version int `json:"version"`
}

// listVersions returns the history of the default set, newest first.
func (s *service) listVersions(ctx context.Context) ([]versionSummary, error) {
	q := dbgen.New(s.deps.DB.Pool)
	out := []versionSummary{}
	set, err := q.GetPolicySetByName(ctx, defaultSet)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("policy: read set: %w", err)
	}
	rows, err := q.ListPolicyVersions(ctx, set.ID)
	if err != nil {
		return nil, fmt.Errorf("policy: list versions: %w", err)
	}
	for _, row := range rows {
		v := toVersionView(row)
		out = append(out, versionSummary{
			Version: v.Version, Status: v.Status, Note: v.Note, PublishedBy: v.PublishedBy,
			PublishedAt: v.PublishedAt, CreatedAt: v.CreatedAt,
		})
	}
	return out, nil
}

// getVersion returns one version with its text.
func (s *service) getVersion(ctx context.Context, number int) (versionView, error) {
	q := dbgen.New(s.deps.DB.Pool)
	set, err := q.GetPolicySetByName(ctx, defaultSet)
	if errors.Is(err, pgx.ErrNoRows) {
		return versionView{}, errNoVersion
	}
	if err != nil {
		return versionView{}, fmt.Errorf("policy: read set: %w", err)
	}
	v, err := q.GetPolicyVersionByNumber(ctx, dbgen.GetPolicyVersionByNumberParams{PolicySetID: set.ID, Version: int32(number)}) //nolint:gosec // bounded by the route
	if errors.Is(err, pgx.ErrNoRows) {
		return versionView{}, errNoVersion
	}
	if err != nil {
		return versionView{}, fmt.Errorf("policy: read version: %w", err)
	}
	return toVersionView(v), nil
}

// lockedSet locks the default set and returns it with its active version, if
// any. A set that a file manages cannot be changed here.
func lockedSet(ctx context.Context, q *dbgen.Queries) (dbgen.PolicySet, *dbgen.PolicyVersion, error) {
	set, err := q.LockPolicySet(ctx, defaultSet)
	if err != nil {
		return dbgen.PolicySet{}, nil, fmt.Errorf("lock set: %w", err)
	}
	if set.ActiveVersionID == nil {
		return set, nil, nil
	}
	active, err := q.GetPolicyVersion(ctx, *set.ActiveVersionID)
	if err != nil {
		return dbgen.PolicySet{}, nil, fmt.Errorf("active version: %w", err)
	}
	if active.PublishedBy == nil {
		return dbgen.PolicySet{}, nil, errManagedByFile
	}
	return set, &active, nil
}

func (s *service) ensureSet(ctx context.Context, q *dbgen.Queries) error {
	id, err := newID()
	if err != nil {
		return err
	}
	if err := q.EnsurePolicySet(ctx, dbgen.EnsurePolicySetParams{ID: id, Name: defaultSet}); err != nil {
		return fmt.Errorf("create set: %w", err)
	}
	return nil
}

// publish makes the draft the active version. The text is checked again, as
// detectors or routes may have changed since it was saved, and one set that
// cannot be read would stop the reload of all sets.
func (s *service) publishDraft(ctx context.Context, body publishBody) (versionView, error) {
	if len(body.Note) > 500 {
		return versionView{}, invalidError{"note": "Use at most 500 characters"}
	}
	who, ok := s.adminFrom(ctx)
	if !ok {
		return versionView{}, errNoAdmin
	}
	var published dbgen.PolicyVersion
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := s.ensureSet(ctx, q); err != nil {
			return err
		}
		set, active, err := lockedSet(ctx, q)
		if err != nil {
			return err
		}
		draft, err := q.GetDraftPolicyVersion(ctx, defaultSet)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoDraft
		}
		if err != nil {
			return fmt.Errorf("read draft: %w", err)
		}
		if err := s.mustBeValid(ctx, draft.SourceYaml); err != nil {
			return err
		}
		if active != nil {
			if err := q.ReplacePolicyVersion(ctx, active.ID); err != nil {
				return fmt.Errorf("replace version: %w", err)
			}
		}
		note := body.Note
		if note == "" {
			note = draft.Note
		}
		now := s.deps.Clock.Now()
		published, err = q.ActivatePolicyVersion(ctx, dbgen.ActivatePolicyVersionParams{
			ID: draft.ID, Note: note, PublishedBy: &who.ID, PublishedAt: &now,
		})
		if err != nil {
			return fmt.Errorf("activate draft: %w", err)
		}
		if err := q.SetActivePolicyVersion(ctx, dbgen.SetActivePolicyVersionParams{ID: set.ID, ActiveVersionID: &published.ID}); err != nil {
			return fmt.Errorf("activate version: %w", err)
		}
		return nil
	})
	if err != nil {
		return versionView{}, s.versionErr("publish", err)
	}
	s.announce(ctx, int(published.Version))
	s.record(ctx, "policy_published", int(published.Version))
	return toVersionView(published), nil
}

// rollback publishes the text of an earlier version as a new version, so the
// history only grows. The draft is kept.
func (s *service) rollback(ctx context.Context, body rollbackBody) (versionView, error) {
	if body.Version < 1 {
		return versionView{}, invalidError{"version": "Choose a version"}
	}
	who, ok := s.adminFrom(ctx)
	if !ok {
		return versionView{}, errNoAdmin
	}
	var created dbgen.PolicyVersion
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := s.ensureSet(ctx, q); err != nil {
			return err
		}
		set, active, err := lockedSet(ctx, q)
		if err != nil {
			return err
		}
		target, err := q.GetPolicyVersionByNumber(ctx, dbgen.GetPolicyVersionByNumberParams{PolicySetID: set.ID, Version: int32(body.Version)}) //nolint:gosec // checked by the unique key
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoVersion
		}
		if err != nil {
			return fmt.Errorf("read version: %w", err)
		}
		if target.Status == statusDraft {
			return invalidError{"version": "A draft cannot be rolled back to"}
		}
		if active != nil && active.ID == target.ID {
			return invalidError{"version": "This version is already active"}
		}
		if err := s.mustBeValid(ctx, target.SourceYaml); err != nil {
			return err
		}
		if active != nil {
			if err := q.ReplacePolicyVersion(ctx, active.ID); err != nil {
				return fmt.Errorf("replace version: %w", err)
			}
		}
		// The draft holds a number too, so the next one is past it.
		next, err := q.NextPolicyVersion(ctx, set.ID)
		if err != nil {
			return fmt.Errorf("next version: %w", err)
		}
		id, err := newID()
		if err != nil {
			return err
		}
		now := s.deps.Clock.Now()
		created, err = q.CreatePolicyVersion(ctx, dbgen.CreatePolicyVersionParams{
			ID: id, PolicySetID: set.ID, Version: next, SourceYaml: target.SourceYaml,
			Note: "Rollback to version " + strconv.Itoa(body.Version), Status: statusActive,
			PublishedBy: &who.ID, PublishedAt: &now,
		})
		if err != nil {
			return fmt.Errorf("create version: %w", err)
		}
		if err := q.SetActivePolicyVersion(ctx, dbgen.SetActivePolicyVersionParams{ID: set.ID, ActiveVersionID: &created.ID}); err != nil {
			return fmt.Errorf("activate version: %w", err)
		}
		return nil
	})
	if err != nil {
		return versionView{}, s.versionErr("rollback", err)
	}
	s.announce(ctx, int(created.Version))
	s.record(ctx, "policy_rolled_back", int(created.Version))
	return toVersionView(created), nil
}

// mustBeValid fails with a validation error when a text no longer passes.
func (s *service) mustBeValid(ctx context.Context, text string) error {
	_, problems, err := s.inspect(ctx, []byte(text))
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return invalidError{"source_yaml": "The policy has problems. Validate it to see them"}
	}
	return nil
}

// versionErr keeps the errors a client can act on and wraps the rest.
func (s *service) versionErr(op string, err error) error {
	var invalid invalidError
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, errManagedByFile), errors.Is(err, errNoDraft), errors.Is(err, errNoVersion),
		errors.Is(err, errNoAdmin), errors.As(err, &invalid):
		return err
	case errors.As(err, &pgErr) && pgErr.Code == uniqueViolation:
		return errVersionConflict
	}
	return fmt.Errorf("policy: %s: %w", op, err)
}

// announce tells the other instances to reload. It is best effort, as they
// also reload on a timer (plan 8.7).
func (s *service) announce(ctx context.Context, version int) {
	s.store.forget()
	if s.deps.Cache == nil {
		return
	}
	publishCtx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()
	_ = s.deps.Cache.Publish(publishCtx, cache.Event{Type: cache.EventPolicyPublished, Version: version})
}

func newID() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("new id: %w", err)
	}
	return id, nil
}

// adminFrom names the admin of a request. Tests replace it.
func (s *service) adminFrom(ctx context.Context) (identity.Admin, bool) {
	if s.actor != nil {
		return s.actor(ctx)
	}
	return identity.AdminFrom(ctx)
}
