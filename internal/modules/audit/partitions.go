package audit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// Monthly partitions of audit_events. Their names and bounds cannot be query
// parameters, so this SQL is written here and built from dates only.

const (
	// monthsAhead partitions are kept ready after the current one.
	monthsAhead     = 2
	partitionFormat = "audit_events_y2006m01"
)

func monthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// maintain creates the partitions that are due and deletes the months older
// than the retention time.
func maintain(ctx context.Context, database *db.DB, now time.Time, retentionDays int) error {
	if database == nil {
		return errors.New("audit: no database")
	}
	for i := range monthsAhead + 1 {
		month := monthStart(now).AddDate(0, i, 0)
		if err := locked(ctx, database, func(tx pgx.Tx) error { return createPartition(ctx, tx, month) }); err != nil {
			return fmt.Errorf("audit: partition %s: %w", month.Format("2006-01"), err)
		}
	}
	if retentionDays <= 0 {
		return nil
	}
	cutoff := monthStart(now.AddDate(0, 0, -retentionDays))
	err := locked(ctx, database, func(tx pgx.Tx) error { return expire(ctx, tx, now, cutoff, retentionDays) })
	if err != nil {
		return fmt.Errorf("audit: retention: %w", err)
	}
	return nil
}

// lockTimeout bounds the wait for a table lock. Writers wait for the chain lock
// meanwhile, so maintenance gives up and tries again later rather than sit
// behind a long reader, such as a backup or a verification. It must stay well
// below writeTimeout, so that the stalled writers are not seen as failing.
const lockTimeout = "3s"

// locked runs fn while no events are being written.
func locked(ctx context.Context, database *db.DB, fn func(pgx.Tx) error) error {
	return database.WithTx(ctx, func(tx pgx.Tx) error {
		if err := lockChain(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `set local lock_timeout = '`+lockTimeout+`'`); err != nil {
			return fmt.Errorf("lock timeout: %w", err)
		}
		return fn(tx)
	})
}

// createPartition adds the partition of a month. Events of that month that
// landed in the default partition move into it, as Postgres refuses the
// partition otherwise.
func createPartition(ctx context.Context, tx pgx.Tx, month time.Time) error {
	name := month.Format(partitionFormat)
	var exists bool
	if err := tx.QueryRow(ctx, `select to_regclass($1) is not null`, name).Scan(&exists); err != nil || exists {
		return err
	}
	from, to := month.Format(time.RFC3339), month.AddDate(0, 1, 0).Format(time.RFC3339)
	for _, statement := range []string{
		fmt.Sprintf(`create table %s (like audit_events including defaults including constraints)`, name),
		fmt.Sprintf(`with moved as (delete from audit_events_default where ts >= '%s' and ts < '%s' returning *)
			insert into %s select * from moved`, from, to, name),
		fmt.Sprintf(`alter table audit_events attach partition %s for values from ('%s') to ('%s')`, name, from, to),
	} {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// expire deletes everything before cutoff and records where the chain now
// starts.
func expire(ctx context.Context, tx pgx.Tx, now, cutoff time.Time, days int) error {
	queries := dbgen.New(tx)
	rows, err := tx.Query(ctx, `select c.relname from pg_inherits i join pg_class c on c.oid = i.inhrelid
		where i.inhparent = 'audit_events'::regclass`)
	if err != nil {
		return err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var old []string
	for _, name := range names {
		month, err := time.Parse(partitionFormat, name)
		if err == nil && !month.AddDate(0, 1, 0).After(cutoff) {
			old = append(old, name)
		}
	}

	last, err := queries.GetLastChainLinkBefore(ctx, cutoff)
	switch {
	case errors.Is(err, pgx.ErrNoRows): // nothing to record
	case err != nil:
		return err
	default:
		// Written before the deletion, as it extends the chain from its head.
		record := newPending(Event{
			Kind: KindAdmin, Action: ActionRetention, TargetType: "audit_events",
			Details: retentionDetails(last.Seq, last.Hash, days),
		}, now)
		if err := appendEvents(ctx, queries, []pending{record}); err != nil {
			return err
		}
	}
	for _, name := range old {
		// The name matched the format above.
		if _, err := tx.Exec(ctx, fmt.Sprintf(`drop table %s`, name)); err != nil {
			return err
		}
	}
	return queries.DeleteDefaultAuditEventsBefore(ctx, cutoff)
}
