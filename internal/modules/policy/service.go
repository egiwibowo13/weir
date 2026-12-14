package policy

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/weirhq/weir/internal/modules/policy/dbgen"
	"github.com/weirhq/weir/internal/platform/cache"
)

const (
	defaultSet    = "default"
	statusActive  = "active"
	fileVersionBy = "weir.yaml"
	// publishTimeout keeps a Redis outage from delaying startup.
	publishTimeout = time.Second
)

type service struct {
	deps  Deps
	store *store
}

type source struct{ set, yaml string }

// SyncFiles publishes a new version for each set whose content changed, and
// deactivates sets that were published from a file that is gone. Nothing is
// published when a file is not valid.
func (s *service) SyncFiles(ctx context.Context, files [][]byte) error {
	sources, err := s.parseSources(ctx, files)
	if err != nil {
		return err
	}
	var published []int
	err = s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		published = nil
		q := dbgen.New(tx)
		kept := map[string]bool{}
		for _, src := range sources {
			version, err := s.publish(ctx, q, src)
			if err != nil {
				return fmt.Errorf("set %s: %w", src.set, err)
			}
			if version > 0 {
				published = append(published, version)
			}
			kept[src.set] = true
		}
		return deactivate(ctx, q, kept)
	})
	if err != nil {
		return fmt.Errorf("policy: sync files: %w", err)
	}
	s.store.current.Store(nil) // read again on the next request
	for _, version := range published {
		// Best effort: instances also reload on a timer (plan 8.7).
		publishCtx, cancel := context.WithTimeout(ctx, publishTimeout)
		_ = s.deps.Cache.Publish(publishCtx, cache.Event{Type: cache.EventPolicyPublished, Version: version})
		cancel()
	}
	return nil
}

// parseSources validates every file. Errors do not quote their content.
func (s *service) parseSources(ctx context.Context, files [][]byte) ([]source, error) {
	var out []source
	var detectors, routeNames []string
	seen := map[string]bool{}
	for i, content := range files {
		doc, problems := parse(content)
		if len(problems) == 0 {
			var err error
			// The other modules are asked only for what a file refers to.
			for _, r := range doc.Policies {
				if r.When.Detection != nil && detectors == nil {
					if detectors, err = s.deps.Privacy.Types(ctx); err != nil {
						return nil, fmt.Errorf("policy: list detectors: %w", err)
					}
				}
				if r.Then.Action == ActionRoute && routeNames == nil {
					if routeNames, err = s.deps.Catalog.RouteNames(ctx); err != nil {
						return nil, fmt.Errorf("policy: list routes: %w", err)
					}
				}
			}
			problems = check(doc, detectors, routeNames)
		}
		if len(problems) > 0 {
			return nil, fmt.Errorf("policy: file %d: %w", i+1, &ValidationError{problems})
		}
		if seen[doc.PolicySet] {
			return nil, fmt.Errorf("policy: file %d repeats a policy_set of an earlier file", i+1)
		}
		seen[doc.PolicySet] = true
		out = append(out, source{set: doc.PolicySet, yaml: string(content)})
	}
	return out, nil
}

// publish returns the new version number, or 0 when nothing changed.
func (s *service) publish(ctx context.Context, q *dbgen.Queries, src source) (int, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return 0, fmt.Errorf("new id: %w", err)
	}
	if err := q.EnsurePolicySet(ctx, dbgen.EnsurePolicySetParams{ID: id, Name: src.set}); err != nil {
		return 0, fmt.Errorf("create set: %w", err)
	}
	set, err := q.LockPolicySet(ctx, src.set)
	if err != nil {
		return 0, fmt.Errorf("lock set: %w", err)
	}
	if set.ActiveVersionID != nil {
		active, err := q.GetPolicyVersion(ctx, *set.ActiveVersionID)
		if err != nil {
			return 0, fmt.Errorf("active version: %w", err)
		}
		if active.SourceYaml == src.yaml {
			return 0, nil
		}
		if err := q.ReplacePolicyVersion(ctx, active.ID); err != nil {
			return 0, fmt.Errorf("replace version: %w", err)
		}
	}
	next, err := q.NextPolicyVersion(ctx, set.ID)
	if err != nil {
		return 0, fmt.Errorf("next version: %w", err)
	}
	versionID, err := uuid.NewV7()
	if err != nil {
		return 0, fmt.Errorf("new id: %w", err)
	}
	now := s.deps.Clock.Now()
	// PublishedBy stays empty, which marks a version that came from a file.
	version, err := q.CreatePolicyVersion(ctx, dbgen.CreatePolicyVersionParams{
		ID: versionID, PolicySetID: set.ID, Version: next, SourceYaml: src.yaml,
		Note: fileVersionBy, Status: statusActive, PublishedAt: &now,
	})
	if err != nil {
		return 0, fmt.Errorf("create version: %w", err)
	}
	if err := q.SetActivePolicyVersion(ctx, dbgen.SetActivePolicyVersionParams{ID: set.ID, ActiveVersionID: &version.ID}); err != nil {
		return 0, fmt.Errorf("activate version: %w", err)
	}
	return int(version.Version), nil
}

func deactivate(ctx context.Context, q *dbgen.Queries, kept map[string]bool) error {
	sets, err := q.ListFilePublishedSets(ctx)
	if err != nil {
		return fmt.Errorf("list file sets: %w", err)
	}
	for _, set := range sets {
		if kept[set.Name] {
			continue
		}
		if err := q.ReplacePolicyVersion(ctx, set.VersionID); err != nil {
			return fmt.Errorf("set %s: replace version: %w", set.Name, err)
		}
		if err := q.SetActivePolicyVersion(ctx, dbgen.SetActivePolicyVersionParams{ID: set.ID}); err != nil {
			return fmt.Errorf("set %s: deactivate: %w", set.Name, err)
		}
	}
	return nil
}
