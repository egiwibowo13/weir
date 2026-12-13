// Package db owns the Postgres pool, transactions and migrations.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB is the shared database handle. It satisfies the DBTX interface of the
// generated query packages through Pool.
type DB struct {
	Pool *pgxpool.Pool
}

// Open creates the pool. It does not wait for the server, so the process can
// start while the database is down; use Ping to check readiness.
func Open(ctx context.Context, url string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// The parse error can quote parts of the URL, which holds a password.
		return nil, errors.New("db: invalid database URL")
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.AfterConnect = func(_ context.Context, conn *pgx.Conn) error {
		// pgx otherwise returns times in the zone of the host.
		conn.TypeMap().RegisterType(&pgtype.Type{
			Name: "timestamptz", OID: pgtype.TimestamptzOID, Codec: &pgtype.TimestamptzCodec{ScanLocation: time.UTC},
		})
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: open pool: %w", err)
	}
	return &DB{Pool: pool}, nil
}

// Ping checks that the database answers.
func (d *DB) Ping(ctx context.Context) error {
	if err := d.Pool.Ping(ctx); err != nil {
		return fmt.Errorf("db: ping: %w", err)
	}
	return nil
}

// Close closes the pool.
func (d *DB) Close() { d.Pool.Close() }

// WithTx runs fn in a transaction. It commits when fn returns nil and rolls back
// on error or panic.
func (d *DB) WithTx(ctx context.Context, fn func(pgx.Tx) error) error {
	if err := pgx.BeginFunc(ctx, d.Pool, fn); err != nil {
		return fmt.Errorf("db: transaction: %w", err)
	}
	return nil
}
