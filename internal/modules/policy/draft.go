package policy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/weirhq/weir/internal/modules/audit"
	"github.com/weirhq/weir/internal/modules/identity"
	"github.com/weirhq/weir/internal/modules/policy/dbgen"
)

const statusDraft = "draft"

// maxSourceBytes keeps a policy file to a size a person can read.
const maxSourceBytes = 256 << 10

var (
	errNoDraft       = errors.New("policy: no draft")
	errManagedByFile = errors.New("policy: set is managed by a file")
	errNoApplication = errors.New("policy: unknown application")
)

// invalidError carries what is wrong with a request body, field by field.
type invalidError map[string]string

func (e invalidError) Error() string { return "policy: invalid request" }

// versionView is one version of a policy set, as the admin API shows it.
type versionView struct {
	Version     int        `json:"version"`
	Status      string     `json:"status"`
	Note        string     `json:"note"`
	PublishedBy *string    `json:"published_by"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
	SourceYAML  string     `json:"source_yaml"`
}

func toVersionView(v dbgen.PolicyVersion) versionView {
	out := versionView{
		Version: int(v.Version), Status: v.Status, Note: v.Note, PublishedAt: v.PublishedAt,
		CreatedAt: v.CreatedAt.UTC(), SourceYAML: v.SourceYaml,
	}
	if v.PublishedBy != nil {
		id := v.PublishedBy.String()
		out.PublishedBy = &id
	}
	return out
}

// setView is the default policy set with its active version and its draft.
type setView struct {
	Name          string       `json:"name"`
	ManagedByFile bool         `json:"managed_by_file"`
	Active        *versionView `json:"active"`
	Draft         *versionView `json:"draft"`
}

// problemView is one mistake in a policy text. Line is empty because the
// checks work on the parsed document.
type problemView struct {
	Line    *int   `json:"line"`
	Message string `json:"message"`
}

type validationView struct {
	Valid  bool          `json:"valid"`
	Errors []problemView `json:"errors"`
}

func toProblemViews(problems []Problem) []problemView {
	out := make([]problemView, 0, len(problems))
	for _, p := range problems {
		message := p.Message
		switch {
		case p.Policy > 0 && p.Field != "":
			message = fmt.Sprintf("Policy %d, %s %s", p.Policy, p.Field, p.Message)
		case p.Field != "":
			message = p.Field + " " + p.Message
		}
		out = append(out, problemView{Message: message})
	}
	return out
}

// inspect validates a policy text. It asks the other modules only for what the
// text refers to. An error means a module could not answer.
func (s *service) inspect(ctx context.Context, content []byte) (document, []Problem, error) {
	if len(content) > maxSourceBytes {
		return document{}, []Problem{{Field: "file", Message: "is too large"}}, nil
	}
	doc, problems := parse(content)
	if len(problems) > 0 {
		return doc, problems, nil
	}
	var detectors, routeNames []string
	var err error
	for _, r := range doc.Policies {
		if r.When.Detection != nil && detectors == nil {
			if detectors, err = s.deps.Privacy.Types(ctx); err != nil {
				return doc, nil, fmt.Errorf("policy: list detectors: %w", err)
			}
		}
		if r.Then.Action == ActionRoute && routeNames == nil {
			if routeNames, err = s.deps.Catalog.RouteNames(ctx); err != nil {
				return doc, nil, fmt.Errorf("policy: list routes: %w", err)
			}
		}
	}
	return doc, check(doc, detectors, routeNames), nil
}

// getSet reads the default policy set.
func (s *service) getSet(ctx context.Context) (setView, error) {
	q := dbgen.New(s.deps.DB.Pool)
	out := setView{Name: defaultSet}
	active, err := q.GetActivePolicyVersion(ctx, defaultSet)
	switch {
	case err == nil:
		view := toVersionView(active)
		out.Active = &view
		out.ManagedByFile = active.PublishedBy == nil
	case !errors.Is(err, pgx.ErrNoRows):
		return setView{}, fmt.Errorf("policy: read active version: %w", err)
	}
	draft, err := q.GetDraftPolicyVersion(ctx, defaultSet)
	switch {
	case err == nil:
		view := toVersionView(draft)
		out.Draft = &view
	case !errors.Is(err, pgx.ErrNoRows):
		return setView{}, fmt.Errorf("policy: read draft: %w", err)
	}
	return out, nil
}

type draftBody struct {
	SourceYAML string `json:"source_yaml"`
	Note       string `json:"note"`
}

// validateText reports what is wrong with a policy text.
func (s *service) validateText(ctx context.Context, body draftBody) (validationView, error) {
	_, problems, err := s.inspect(ctx, []byte(body.SourceYAML))
	if err != nil {
		return validationView{}, err
	}
	return validationView{Valid: len(problems) == 0, Errors: toProblemViews(problems)}, nil
}

// saveDraft keeps the text as the one draft of the set. It is not active.
func (s *service) saveDraft(ctx context.Context, body draftBody) (versionView, error) {
	if len(body.Note) > 500 {
		return versionView{}, invalidError{"note": "Use at most 500 characters"}
	}
	_, problems, err := s.inspect(ctx, []byte(body.SourceYAML))
	if err != nil {
		return versionView{}, err
	}
	if len(problems) > 0 {
		return versionView{}, invalidError{"source_yaml": "The policy has problems. Validate it to see them"}
	}
	var saved dbgen.PolicyVersion
	err = s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("new id: %w", err)
		}
		if err := q.EnsurePolicySet(ctx, dbgen.EnsurePolicySetParams{ID: id, Name: defaultSet}); err != nil {
			return fmt.Errorf("create set: %w", err)
		}
		set, err := q.LockPolicySet(ctx, defaultSet)
		if err != nil {
			return fmt.Errorf("lock set: %w", err)
		}
		if set.ActiveVersionID != nil {
			active, err := q.GetPolicyVersion(ctx, *set.ActiveVersionID)
			if err != nil {
				return fmt.Errorf("active version: %w", err)
			}
			if active.PublishedBy == nil {
				return errManagedByFile
			}
		}
		draft, err := q.GetDraftPolicyVersion(ctx, defaultSet)
		switch {
		case err == nil:
			saved, err = q.UpdateDraftPolicyVersion(ctx, dbgen.UpdateDraftPolicyVersionParams{
				ID: draft.ID, SourceYaml: body.SourceYAML, Note: body.Note,
			})
			if err != nil {
				return fmt.Errorf("update draft: %w", err)
			}
		case errors.Is(err, pgx.ErrNoRows):
			next, err := q.NextPolicyVersion(ctx, set.ID)
			if err != nil {
				return fmt.Errorf("next version: %w", err)
			}
			versionID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("new id: %w", err)
			}
			saved, err = q.CreatePolicyVersion(ctx, dbgen.CreatePolicyVersionParams{
				ID: versionID, PolicySetID: set.ID, Version: next, SourceYaml: body.SourceYAML,
				Note: body.Note, Status: statusDraft,
			})
			if err != nil {
				return fmt.Errorf("create draft: %w", err)
			}
		default:
			return fmt.Errorf("read draft: %w", err)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errManagedByFile) {
			return versionView{}, err
		}
		return versionView{}, fmt.Errorf("policy: save draft: %w", err)
	}
	s.record(ctx, "policy_draft_saved", int(saved.Version))
	return toVersionView(saved), nil
}

// record writes an audit event that names the version only.
func (s *service) record(ctx context.Context, action string, version int) {
	if s.deps.Audit == nil {
		return
	}
	ev := audit.Event{Kind: audit.KindAdmin, Action: action, TargetType: "policy_set", TargetID: defaultSet, Details: map[string]any{"version": version}}
	if who, ok := identity.AdminFrom(ctx); ok {
		ev.AdminID = &who.ID
	}
	s.deps.Audit.Write(ev)
}
