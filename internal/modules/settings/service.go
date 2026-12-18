package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/settings/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/config"
)

const defaultProject = "default"

type service struct {
	deps Deps
	// managed lists the settings that weir.yaml sets, known after Sync.
	managed atomic.Pointer[[]string]
	// instance tells our own events from those of other instances.
	instance string
	mu       sync.Mutex
	hooks    []func(context.Context)
}

// Sync is safe to run on every start and from several instances. It applies the
// organization, then the catalog, then the policies.
func (s *service) Sync(ctx context.Context, cfg *config.Config) error {
	s.managed.Store(managedKeys(cfg))
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockSettings(ctx); err != nil {
			return fmt.Errorf("lock: %w", err)
		}
		if err := syncOrganization(ctx, q, cfg); err != nil {
			return fmt.Errorf("organization: %w", err)
		}
		if err := syncProject(ctx, q, cfg); err != nil {
			return fmt.Errorf("project: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("settings: sync: %w", err)
	}
	if err := s.warnPacks(ctx); err != nil {
		return err
	}

	err = s.deps.Catalog.SyncFile(ctx, catalog.FileCatalog{Providers: cfg.Providers, Models: cfg.Models, Routes: cfg.Routes})
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}

	var sources [][]byte
	for i, path := range cfg.Policies.Files {
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("settings: policy file %d: %w", i+1, err)
		}
		sources = append(sources, content)
	}
	if err := s.deps.Policy.SyncFiles(ctx, sources); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	return nil
}

// fileSettings maps a key of organization.settings to its key in weir.yaml.
func fileSettings(cfg *config.Config) []struct {
	key, fileKey string
	value        any
} {
	return []struct {
		key, fileKey string
		value        any
	}{
		{"default_mode", "privacy.default_mode", cfg.Privacy.DefaultMode},
		{"detector_packs", "privacy.detector_packs", cfg.Privacy.DetectorPacks},
		{"ner_enabled", "privacy.ner.enabled", cfg.Privacy.NER.Enabled},
		{"retention_days", "audit.retention_days", cfg.Audit.RetentionDays},
	}
}

// syncOrganization creates the row with defaults. Afterwards only keys written
// in weir.yaml overwrite it, so dashboard changes to other keys survive.
func syncOrganization(ctx context.Context, q *dbgen.Queries, cfg *config.Config) error {
	current, err := q.GetOrganization(ctx)
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("read: %w", err)
	}

	stored := map[string]any{}
	if exists {
		if err := json.Unmarshal(current.Settings, &stored); err != nil {
			return fmt.Errorf("decode settings: %w", err)
		}
	}
	for _, f := range fileSettings(cfg) {
		if !exists || cfg.Has(f.fileKey) {
			stored[f.key] = f.value
		}
	}
	encoded, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}

	if !exists {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("new id: %w", err)
		}
		_, err = q.CreateOrganization(ctx, dbgen.CreateOrganizationParams{
			ID: id, Name: cfg.Organization.Name, Timezone: cfg.Organization.Timezone, Settings: encoded,
		})
		if err != nil {
			return fmt.Errorf("create: %w", err)
		}
		return nil
	}

	update := dbgen.UpdateOrganizationParams{ID: current.ID, Name: current.Name, Timezone: current.Timezone, Settings: encoded}
	if cfg.Has("organization.name") {
		update.Name = cfg.Organization.Name
	}
	if cfg.Has("organization.timezone") {
		update.Timezone = cfg.Organization.Timezone
	}
	if err := q.UpdateOrganization(ctx, update); err != nil {
		return fmt.Errorf("update: %w", err)
	}
	return nil
}

func syncProject(ctx context.Context, q *dbgen.Queries, cfg *config.Config) error {
	projects, err := q.ListProjects(ctx)
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}
	mode := dbgen.PrivacyMode(cfg.Privacy.DefaultMode)
	if len(projects) == 0 {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("new id: %w", err)
		}
		if _, err := q.CreateProject(ctx, dbgen.CreateProjectParams{ID: id, Name: defaultProject, DefaultMode: mode}); err != nil {
			return fmt.Errorf("create: %w", err)
		}
		return nil
	}
	if cfg.Has("privacy.default_mode") {
		if err := q.SetProjectMode(ctx, dbgen.SetProjectModeParams{ID: projects[0].ID, DefaultMode: mode}); err != nil {
			return fmt.Errorf("set mode: %w", err)
		}
	}
	return nil
}

// warnPacks tells the operator when the chosen packs leave out secrets, which
// run all the same.
func (s *service) warnPacks(ctx context.Context) error {
	packs, err := s.DetectorPacks(ctx)
	if err != nil {
		return err
	}
	if packs != nil && !slices.Contains(packs, "secrets") {
		s.deps.Logger.WarnContext(ctx, "detector_packs does not list secrets, secret detection stays on")
	}
	return nil
}

// storedSettings is the part of organization.settings that has a field in the API.
type storedSettings struct {
	DefaultMode   string   `json:"default_mode"`
	DetectorPacks []string `json:"detector_packs"`
	NEREnabled    bool     `json:"ner_enabled"`
	RetentionDays int      `json:"retention_days"`
}

func (s *service) stored(ctx context.Context) (storedSettings, error) {
	org, err := dbgen.New(s.deps.DB.Pool).GetOrganization(ctx)
	if err != nil {
		return storedSettings{}, fmt.Errorf("settings: read organization: %w", err)
	}
	var out storedSettings
	if err := json.Unmarshal(org.Settings, &out); err != nil {
		return storedSettings{}, fmt.Errorf("settings: decode settings: %w", err)
	}
	return out, nil
}

// DetectorPacks implements Service. Sync has already written the values of
// weir.yaml over the stored ones.
func (s *service) DetectorPacks(ctx context.Context) ([]string, error) {
	stored, err := s.stored(ctx)
	if err != nil {
		return nil, err
	}
	return stored.DetectorPacks, nil
}

// DefaultProjectID implements Service.
func (s *service) DefaultProjectID(ctx context.Context) (uuid.UUID, error) {
	projects, err := dbgen.New(s.deps.DB.Pool).ListProjects(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("settings: list projects: %w", err)
	}
	if len(projects) == 0 {
		return uuid.Nil, errors.New("settings: no project yet")
	}
	return projects[0].ID, nil
}

// Timezone implements Service.
func (s *service) Timezone(ctx context.Context) (string, error) {
	org, err := dbgen.New(s.deps.DB.Pool).GetOrganization(ctx)
	if err != nil {
		return "", fmt.Errorf("settings: read organization: %w", err)
	}
	return org.Timezone, nil
}

// RetentionDays implements audit.RetentionSource.
func (s *service) RetentionDays(ctx context.Context) (int, error) {
	stored, err := s.stored(ctx)
	if err != nil {
		return 0, err
	}
	return stored.RetentionDays, nil
}

// NEREnabled implements privacy.NERSource.
func (s *service) NEREnabled(ctx context.Context) (bool, error) {
	stored, err := s.stored(ctx)
	if err != nil {
		return false, err
	}
	return stored.NEREnabled, nil
}

// managedKeys lists the settings that weir.yaml sets.
func managedKeys(cfg *config.Config) *[]string {
	keys := []string{}
	if cfg.Has("organization.name") {
		keys = append(keys, "name")
	}
	if cfg.Has("organization.timezone") {
		keys = append(keys, "timezone")
	}
	for _, f := range fileSettings(cfg) {
		if cfg.Has(f.fileKey) {
			keys = append(keys, f.key)
		}
	}
	return &keys
}
