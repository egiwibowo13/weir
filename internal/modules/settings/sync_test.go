package settings

import (
	"context"
	"encoding/base64"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/modules/settings/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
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

// weir.yaml wins for the packs it sets, the stored choice survives otherwise,
// and leaving out secrets is accepted with a warning.
func TestDetectorPacks(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	svc := New(Deps{
		DB: database, Catalog: &fakeCatalog{}, Policy: &fakePolicy{},
		Logger: slog.New(slog.NewTextHandler(&logs, nil)),
	}).Service()
	if _, err := svc.DetectorPacks(ctx); err == nil {
		t.Error("no error without an organization")
	}

	for _, step := range []struct {
		name      string
		dashboard string // stored before the start, when not empty
		yaml      string
		want      []string
		warns     bool
	}{
		{"defaults", "", "", []string{"global", "indonesia", "secrets"}, false},
		{"dashboard choice survives", `["global"]`, "", []string{"global"}, true},
		{"file wins", `["indonesia"]`, "privacy: { detector_packs: [global, secrets] }", []string{"global", "secrets"}, false},
		{"file without secrets", "", "privacy: { detector_packs: [indonesia] }", []string{"indonesia"}, true},
		{"empty list in the file", "", "privacy: { detector_packs: [] }", []string{}, true},
		{"nothing stored", `null`, "", nil, false},
	} {
		if step.dashboard != "" {
			_, err := database.Pool.Exec(ctx, `update organization set settings = jsonb_set(settings, '{detector_packs}', $1::jsonb)`, step.dashboard)
			if err != nil {
				t.Fatal(err)
			}
		}
		logs.Reset()
		if err := svc.Sync(ctx, load(t, step.yaml)); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		got, err := svc.DetectorPacks(ctx)
		if err != nil || !slices.Equal(got, step.want) || (got == nil) != (step.want == nil) {
			t.Errorf("%s: got %#v, err %v", step.name, got, err)
		}
		if warned := strings.Contains(logs.String(), "secret detection stays on"); warned != step.warns {
			t.Errorf("%s: warned %v, log %q", step.name, warned, logs.String())
		}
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
