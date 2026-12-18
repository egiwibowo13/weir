package catalog

import (
	"context"
	"testing"

	"github.com/egiwibowo13/weir/internal/modules/catalog/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

func ptr[T any](v T) *T { return &v }

func TestSyncFile(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	svc := New(Deps{DB: database, Crypto: cipher}).Service()
	q := dbgen.New(database.Pool)

	posture := config.Posture{Location: "Cloud", ZeroRetention: "enabled", TrainingUse: "no"}
	route := config.Route{Primary: "big", Fallback: "small", TimeoutMS: ptr(1000), MaxRetries: ptr(1)}
	file := FileCatalog{
		Providers: map[string]config.Provider{
			"cloud": {Kind: "openai", APIKey: "sk-sample", Posture: posture},
			"local": {Kind: "ollama", BaseURL: "http://ollama:11434", Posture: config.Posture{ZeroRetention: "local_only", TrainingUse: "no"}},
		},
		Models: map[string]config.Model{
			"big":   {Provider: "cloud", Model: "m1", DisplayName: "Big", MaxClass: "confidential", PriceInPerMTok: "3.00"},
			"small": {Provider: "local", Model: "m2", DisplayName: "Small", MaxClass: "restricted"},
		},
		Routes: map[string]config.Route{"chat": route},
	}

	type state struct {
		providers []dbgen.Provider
		models    []dbgen.Model
		routes    []dbgen.Route
	}
	sync := func() state {
		t.Helper()
		if err := svc.SyncFile(ctx, file); err != nil {
			t.Fatal(err)
		}
		var s state
		var errP, errM, errR error
		s.providers, errP = q.ListProviders(ctx)
		s.models, errM = q.ListModels(ctx)
		s.routes, errR = q.ListRoutes(ctx)
		if errP != nil || errM != nil || errR != nil {
			t.Fatal(errP, errM, errR)
		}
		return s
	}

	first := sync()
	if _, err := database.Pool.Exec(ctx, `update providers set posture_verified_at = now(), health = 'healthy'`); err != nil {
		t.Fatal(err)
	}
	// A dashboard entity must never be disabled by the file.
	if _, err := database.Pool.Exec(ctx, `insert into providers (id, slug, kind) values (gen_random_uuid(), 'manual', 'openai')`); err != nil {
		t.Fatal(err)
	}

	second := sync()
	if len(second.providers) != 3 || len(second.models) != 2 || len(second.routes) != 1 {
		t.Fatalf("duplicates: %d %d %d", len(second.providers), len(second.models), len(second.routes))
	}
	cloud := second.providers[0]
	if cloud.ID != first.providers[0].ID || cloud.PostureVerifiedAt == nil || cloud.Health != dbgen.HealthStatusHealthy {
		t.Errorf("unchanged provider lost state: %+v", cloud.Slug)
	}
	plain, err := cipher.Decrypt(cloud.CredentialsEnc)
	if err != nil || string(plain) != "sk-sample" {
		t.Error("credential is not stored encrypted")
	}
	if second.providers[1].CredentialsEnc != nil {
		t.Error("provider without a key has credentials")
	}
	big := second.models[0]
	if big.PriceInPerMtok == nil || big.PriceInPerMtok.String() != "3" || big.PriceOutPerMtok != nil {
		t.Errorf("prices: %v %v", big.PriceInPerMtok, big.PriceOutPerMtok)
	}
	if second.routes[0].FallbackModelID == nil || *second.routes[0].FallbackModelID != second.models[1].ID {
		t.Error("fallback not linked")
	}

	changed := file.Providers["cloud"]
	changed.Posture.ZeroRetention = "not_available"
	file.Providers = map[string]config.Provider{"cloud": changed}
	file.Models = map[string]config.Model{"big": file.Models["big"]}
	file.Routes = nil
	third := sync()

	enabled := map[string]bool{}
	for _, p := range third.providers {
		enabled["provider "+p.Slug] = p.Enabled
	}
	for _, m := range third.models {
		enabled["model "+m.Slug] = m.Enabled
	}
	for _, r := range third.routes {
		enabled["route "+r.Name] = r.Enabled
	}
	for name, want := range map[string]bool{
		"provider cloud": true, "provider local": false, "provider manual": true,
		"model big": true, "model small": false, "route chat": false,
	} {
		if got, ok := enabled[name]; !ok || got != want {
			t.Errorf("%s: enabled %v (present %v), want %v", name, got, ok, want)
		}
	}
	if third.providers[0].PostureVerifiedAt != nil {
		t.Error("changed posture kept its verification")
	}
}
