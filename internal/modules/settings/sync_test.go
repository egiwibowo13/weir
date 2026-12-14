package settings

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/weirhq/weir/internal/modules/catalog"
	"github.com/weirhq/weir/internal/modules/policy"
	"github.com/weirhq/weir/internal/modules/settings/dbgen"
	"github.com/weirhq/weir/internal/platform/config"
	"github.com/weirhq/weir/internal/platform/db/dbtest"
)

// fakeCatalog implements the one method settings uses.
type fakeCatalog struct {
	catalog.Service
	file catalog.FileCatalog
}

func (f *fakeCatalog) SyncFile(_ context.Context, file catalog.FileCatalog) error {
	f.file = file
	return nil
}

type fakePolicy struct {
	policy.Service
	sources [][]byte
}

func (f *fakePolicy) SyncFiles(_ context.Context, sources [][]byte) error {
	f.sources = sources
	return nil
}

func load(t *testing.T, yamlText string) *config.Config {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"weir.yaml": yamlText, "p.yaml": "policy_set: default"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env := map[string]string{
		"WEIR_CONFIG":       filepath.Join(dir, "weir.yaml"),
		"WEIR_DATABASE_URL": "postgres://db/weir",
		"WEIR_REDIS_URL":    "redis://redis:6379",
		"WEIR_MASTER_KEY":   base64.StdEncoding.EncodeToString(make([]byte, 32)),
	}
	cfg, err := config.Load(func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestSync(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	cat, pol := &fakeCatalog{}, &fakePolicy{}
	svc := New(Deps{DB: database, Catalog: cat, Policy: pol}).Service()
	q := dbgen.New(database.Pool)

	sync := func(yamlText string) (dbgen.Organization, []dbgen.Project) {
		t.Helper()
		if err := svc.Sync(ctx, load(t, yamlText)); err != nil {
			t.Fatal(err)
		}
		org, err := q.GetOrganization(ctx)
		if err != nil {
			t.Fatal(err)
		}
		projects, err := q.ListProjects(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return org, projects
	}

	org, projects := sync("organization: { name: Acme }\npolicies: { files: [p.yaml] }\n")
	if org.Name != "Acme" || org.Timezone != "UTC" || len(projects) != 1 || projects[0].DefaultMode != dbgen.PrivacyModeBalanced {
		t.Fatalf("first sync: %+v %+v", org, projects)
	}
	if len(pol.sources) != 1 || string(pol.sources[0]) != "policy_set: default" {
		t.Errorf("policy sources: %q", pol.sources)
	}

	// Simulate changes made in the dashboard.
	if _, err := database.Pool.Exec(ctx, `update organization set timezone = 'Asia/Jakarta',
		settings = settings || '{"retention_days": 30, "extra": true}'`); err != nil {
		t.Fatal(err)
	}
	second, projects := sync("organization: { name: Acme Two }\nprivacy: { default_mode: strict }\n")
	if second.ID != org.ID || len(projects) != 1 {
		t.Fatal("duplicate rows")
	}
	if second.Name != "Acme Two" || second.Timezone != "Asia/Jakarta" || projects[0].DefaultMode != dbgen.PrivacyModeStrict {
		t.Errorf("second sync: %+v %+v", second, projects)
	}
	want := `{"extra": true, "ner_enabled": true, "default_mode": "strict", "detector_packs": ["global", "indonesia", "secrets"], "retention_days": 30}`
	var same bool
	if err := database.Pool.QueryRow(ctx, `select settings = $1::jsonb from organization`, want).Scan(&same); err != nil || !same {
		t.Errorf("settings = %s, err %v", second.Settings, err)
	}
}

func TestDefaultProjectID(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	svc := New(Deps{DB: database, Catalog: &fakeCatalog{}, Policy: &fakePolicy{}}).Service()
	if _, err := svc.DefaultProjectID(ctx); err == nil {
		t.Error("no error without a project")
	}
	if err := svc.Sync(ctx, load(t, "")); err != nil {
		t.Fatal(err)
	}
	if id, err := svc.DefaultProjectID(ctx); err != nil || id.Version() != 7 {
		t.Errorf("id %v, err %v", id, err)
	}
}
