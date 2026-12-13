package policy

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"gopkg.in/yaml.v3"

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

type service struct{ deps Deps }

type source struct{ set, yaml string }

// SyncFiles publishes a new version for each set whose content changed, and
// deactivates sets that were published from a file that is gone.
func (s service) SyncFiles(ctx context.Context, files [][]byte) error {
	sources, err := parseSources(files)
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
	for _, version := range published {
		// Best effort: instances also reload on a timer (plan 8.7).
		publishCtx, cancel := context.WithTimeout(ctx, publishTimeout)
		_ = s.deps.Cache.Publish(publishCtx, cache.Event{Type: cache.EventPolicyPublished, Version: version})
		cancel()
	}
	return nil
}

// parseSources reads only the set name. Full validation comes with the DSL
// (T23). Errors must not quote the file content.
func parseSources(files [][]byte) ([]source, error) {
	var out []source
	seen := map[string]bool{}
	for i, content := range files {
		var head struct {
			PolicySet string `yaml:"policy_set"`
		}
		if err := yaml.Unmarshal(content, &head); err != nil {
			return nil, fmt.Errorf("policy: file %d is not valid YAML", i+1)
		}
		if head.PolicySet == "" {
			head.PolicySet = defaultSet
		}
		if seen[head.PolicySet] {
			return nil, fmt.Errorf("policy: file %d repeats a policy_set of an earlier file", i+1)
		}
		seen[head.PolicySet] = true
		out = append(out, source{set: head.PolicySet, yaml: string(content)})
	}
	return out, nil
}

// publish returns the new version number, or 0 when nothing changed.
func (s service) publish(ctx context.Context, q *dbgen.Queries, src source) (int, error) {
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
