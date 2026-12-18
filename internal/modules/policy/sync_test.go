package policy

import (
	"context"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/egiwibowo13/weir/internal/modules/policy/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

func TestSyncFiles(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	// Redis is down: publishing must not fail the sync.
	noRedis, err := cache.Open("redis://127.0.0.1:1", prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	svc := New(Deps{DB: database, Cache: noRedis, Clock: clock.System{}}).Service()
	q := dbgen.New(database.Pool)

	sync := func(sources ...string) {
		t.Helper()
		var files [][]byte
		for _, s := range sources {
			files = append(files, []byte(s))
		}
		if err := svc.SyncFiles(ctx, files); err != nil {
			t.Fatal(err)
		}
	}
	active := func(set string) (version int32, ok bool) {
		t.Helper()
		v, err := q.GetActivePolicyVersion(ctx, set)
		if err != nil {
			return 0, false
		}
		return v.Version, true
	}
	expect := func(set string, want int32, wantActive bool) {
		t.Helper()
		if v, ok := active(set); v != want || ok != wantActive {
			t.Errorf("%s: version %d active %v, want %d %v", set, v, ok, want, wantActive)
		}
	}

	v1, v2 := "policies: []\n", "policy_set: default\npolicies: []\n"
	other := "policy_set: other\n"
	sync(v1, other)
	sync(v1, other)
	expect("default", 1, true)
	sync(v2, other)
	expect("default", 2, true)
	expect("other", 1, true)

	// A version published in the dashboard survives removal of the file.
	if _, err := database.Pool.Exec(ctx, `
		with a as (insert into admins (id, email, name, password_hash) values (gen_random_uuid(), 'a@example.com', 'A', 'x') returning id)
		update policy_versions set published_by = (select id from a)
		where policy_set_id = (select id from policy_sets where name = 'other')`); err != nil {
		t.Fatal(err)
	}
	sync()
	expect("default", 0, false)
	expect("other", 1, true)
	sync(v2)
	expect("default", 3, true)

	for _, bad := range [][][]byte{
		{[]byte("policy_set: [SENSITIVE")},
		{[]byte("policy_set: SENSITIVE"), []byte("policy_set: SENSITIVE")},
	} {
		err := svc.SyncFiles(ctx, bad)
		if err == nil || strings.Contains(err.Error(), "SENSITIVE") {
			t.Errorf("err = %v", err)
		}
	}
}
