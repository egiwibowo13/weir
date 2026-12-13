package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrations embed.FS

// MigrationStatus describes one migration file.
type MigrationStatus struct {
	Version int64
	Name    string
	Applied bool
}

// MigrateUp applies all pending migrations and returns how many ran.
func (d *DB) MigrateUp(ctx context.Context) (int, error) {
	var applied int
	err := d.withGoose(func(p *goose.Provider) error {
		results, err := p.Up(ctx)
		applied = len(results)
		return err
	})
	return applied, err
}

// MigrateDown reverts all migrations. It deletes all data and exists for tests.
func (d *DB) MigrateDown(ctx context.Context) error {
	return d.withGoose(func(p *goose.Provider) error {
		_, err := p.DownTo(ctx, 0)
		return err
	})
}

// MigrationStatus lists the migrations and whether each one is applied.
func (d *DB) MigrationStatus(ctx context.Context) ([]MigrationStatus, error) {
	var out []MigrationStatus
	err := d.withGoose(func(p *goose.Provider) error {
		statuses, err := p.Status(ctx)
		for _, s := range statuses {
			out = append(out, MigrationStatus{
				Version: s.Source.Version,
				Name:    s.Source.Path,
				Applied: s.State == goose.StateApplied,
			})
		}
		return err
	})
	return out, err
}

// withGoose runs fn with a provider that holds a Postgres advisory lock while
// migrating, so instances that start together do not race.
func (d *DB) withGoose(fn func(*goose.Provider) error) (err error) {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return fmt.Errorf("db: migrations: %w", err)
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("db: migration lock: %w", err)
	}
	sqlDB := stdlib.OpenDBFromPool(d.Pool)
	defer func() {
		if closeErr := sqlDB.Close(); err == nil {
			err = closeErr
		}
	}()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, files, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("db: migration provider: %w", err)
	}
	if err := fn(provider); err != nil {
		return fmt.Errorf("db: migrate: %w", err)
	}
	return nil
}
