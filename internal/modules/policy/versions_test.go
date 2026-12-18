package policy

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

func TestPublishAndRollback(t *testing.T) {
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(context.Background()); err != nil {
		t.Fatal(err)
	}
	noRedis, err := cache.Open("redis://127.0.0.1:1", prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	svc := New(Deps{
		DB: database, Cache: noRedis, Clock: clock.System{}, Catalog: simCatalog{fakeCatalog{routes: testRoutes}},
		Privacy: simPrivacy{},
	}).svc

	admin := uuid.New()
	// The admin row is needed by the foreign key.
	if _, err := database.Pool.Exec(context.Background(),
		`insert into admins (id, email, name, password_hash, is_owner) values ($1, 'a@b.co', 'A', 'x', true)`, admin); err != nil {
		t.Fatal(err)
	}
	svc.actor = func(context.Context) (identity.Admin, bool) { return identity.Admin{ID: admin}, true }
	ctx := context.Background()

	if _, err := svc.publishDraft(ctx, publishBody{}); !errors.Is(err, errNoDraft) {
		t.Fatalf("no draft: %v", err)
	}
	if _, err := svc.rollback(ctx, rollbackBody{Version: 1}); !errors.Is(err, errNoVersion) {
		t.Fatalf("unknown version: %v", err)
	}

	first, err := svc.saveDraft(ctx, draftBody{SourceYAML: maskEmail, Note: "one"})
	if err != nil || first.Version != 1 {
		t.Fatalf("draft = %+v, err %v", first, err)
	}
	pub, err := svc.publishDraft(ctx, publishBody{Note: "go"})
	if err != nil || pub.Version != 1 || pub.Status != "active" || pub.Note != "go" || pub.PublishedBy == nil {
		t.Fatalf("published = %+v, err %v", pub, err)
	}

	// A new draft takes the next number.
	second, err := svc.saveDraft(ctx, draftBody{SourceYAML: blockEmail})
	if err != nil || second.Version != 2 {
		t.Fatalf("draft = %+v, err %v", second, err)
	}
	// A rollback with a draft open must not collide with the draft number.
	if _, err := svc.rollback(ctx, rollbackBody{Version: 1}); err == nil {
		t.Fatal("rollback to the active version was accepted")
	}
	pub2, err := svc.publishDraft(ctx, publishBody{})
	if err != nil || pub2.Version != 2 {
		t.Fatalf("published = %+v, err %v", pub2, err)
	}
	if _, err := svc.saveDraft(ctx, draftBody{SourceYAML: maskEmail}); err != nil {
		t.Fatal(err)
	}
	back, err := svc.rollback(ctx, rollbackBody{Version: 1})
	if err != nil || back.Version != 4 || back.SourceYAML != maskEmail || back.Status != "active" {
		t.Fatalf("rollback = %+v, err %v", back, err)
	}
	// The draft survives and can still be published.
	set, err := svc.getSet(ctx)
	if err != nil || set.Draft == nil || set.Draft.Version != 3 || set.Active == nil || set.Active.Version != 4 {
		t.Fatalf("set = %+v, err %v", set, err)
	}
	if _, err := svc.publishDraft(ctx, publishBody{}); err != nil {
		t.Fatal(err)
	}

	list, err := svc.listVersions(ctx)
	if err != nil || len(list) != 4 || list[0].Version != 4 {
		t.Fatalf("list = %+v, err %v", list, err)
	}
	statuses := map[int]string{}
	for _, v := range list {
		statuses[v.Version] = v.Status
	}
	if statuses[1] != "replaced" || statuses[3] != "active" || statuses[4] != "replaced" {
		t.Errorf("statuses = %v", statuses)
	}
	if _, err := svc.getVersion(ctx, 9); !errors.Is(err, errNoVersion) {
		t.Errorf("get unknown: %v", err)
	}
	if v, err := svc.getVersion(ctx, 2); err != nil || v.SourceYAML != blockEmail {
		t.Errorf("get = %+v, err %v", v, err)
	}

	if err := svc.SyncFiles(context.Background(), [][]byte{[]byte(blockEmail)}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.rollback(ctx, rollbackBody{Version: 1}); !errors.Is(err, errManagedByFile) {
		t.Errorf("file managed: %v", err)
	}
}
