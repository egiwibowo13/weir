package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

func countTables(t *testing.T, d *db.DB) int {
	t.Helper()
	var n int
	err := d.Pool.QueryRow(context.Background(), `select count(*) from information_schema.tables
		where table_schema = 'public' and table_name <> 'goose_db_version'`).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMigrateAndTransactions(t *testing.T) {
	ctx := context.Background()
	d := dbtest.Start(t)
	// 18 tables from plan section 6, one more for the models of an application, and the default audit partition.
	const wantTables = 20

	for round := range 2 {
		applied, err := d.MigrateUp(ctx)
		if err != nil || applied != 4 {
			t.Fatalf("round %d up: applied %d, err %v", round, applied, err)
		}
		if n := countTables(t, d); n != wantTables {
			t.Fatalf("round %d: %d tables, want %d", round, n, wantTables)
		}
		statuses, err := d.MigrationStatus(ctx)
		if err != nil || len(statuses) != 4 || !statuses[3].Applied {
			t.Fatalf("round %d status: %+v, err %v", round, statuses, err)
		}
		if round == 0 {
			if err := d.MigrateDown(ctx); err != nil {
				t.Fatal(err)
			}
			if n := countTables(t, d); n != 0 {
				t.Fatalf("%d tables left after down", n)
			}
		}
	}

	insert := func(tx pgx.Tx, name string) error {
		_, err := tx.Exec(ctx, `insert into projects (id, name) values (gen_random_uuid(), $1)`, name)
		return err
	}
	var now time.Time
	if err := d.Pool.QueryRow(ctx, `select now()`).Scan(&now); err != nil {
		t.Fatal(err)
	}
	if now.Location() != time.UTC {
		t.Errorf("time zone = %v", now.Location())
	}

	failure := errors.New("stop")
	err := d.WithTx(ctx, func(tx pgx.Tx) error {
		if err := insert(tx, "rolled back"); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("err = %v", err)
	}
	if err := d.WithTx(ctx, func(tx pgx.Tx) error { return insert(tx, "kept") }); err != nil {
		t.Fatal(err)
	}
	var names string
	if err := d.Pool.QueryRow(ctx, `select string_agg(name, ',') from projects`).Scan(&names); err != nil {
		t.Fatal(err)
	}
	if names != "kept" {
		t.Errorf("projects = %q", names)
	}
}

func TestOpenInvalidURL(t *testing.T) {
	_, err := db.Open(context.Background(), "postgres://user:s3cret@host:notaport/db")
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("err = %v", err)
	}
}
