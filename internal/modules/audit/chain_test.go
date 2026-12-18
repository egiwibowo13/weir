package audit

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

type fixedClock struct{ at time.Time }

func (c *fixedClock) Now() time.Time { return c.at }

func migrated(t *testing.T) *db.DB {
	t.Helper()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(context.Background()); err != nil {
		t.Fatal(err)
	}
	return database
}

// write stores events through a writer and waits for them.
func write(t *testing.T, m *Module, events ...Event) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.writer.run(ctx)
	}()
	for _, ev := range events {
		m.Writer().Write(ev)
	}
	cancel()
	<-done
}

// full has every column filled with values that Postgres could respell.
func full() Event {
	id := uuid.Must(uuid.NewV7())
	in, out := 12, 0
	cost := decimal.RequireFromString("0.12345678")
	latency := 1500 * time.Microsecond
	return Event{
		Kind: KindRequest, ApplicationID: &id, APIKeyID: &id, ModelID: &id, ProviderID: &id,
		EndUserHash: "ab12", RouteName: "ch<a>t & é  ", Mode: "strict", DataClass: "restricted",
		Detections:       []Detection{{Type: "EMAIL", Count: 2}, {Type: "ID_NIK", Count: 1}},
		OutputDetections: []Detection{{Type: "PHONE", Count: 1}},
		Decision:         "masked", MatchedRules: []string{"b", "a"}, PolicyVersion: 3, TokensIn: &in, TokensOut: &out,
		CostUSD: &cost, LatencyWeir: &latency, LatencyModel: &latency, StatusCode: 200, ErrorCode: "x\x00y",
		Warnings: []string{"attachment_not_checked"},
	}
}

func admin(n int) Event {
	id := uuid.Must(uuid.NewV7())
	return Event{
		Kind: KindAdmin, AdminID: &id, Action: "update", TargetType: "application", TargetID: id.String(),
		Details: map[string]any{"z": n, "a": []string{"<x>"}, "big": int64(9007199254740993)},
	}
}

func check(t *testing.T, m *Module, checked int64, firstBad int64) {
	t.Helper()
	got, err := m.Service().Verify(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if firstBad == 0 {
		if !got.OK || got.FirstBadSeq != nil || got.Checked != checked {
			t.Fatalf("got %+v, want %d events", got, checked)
		}
		return
	}
	if got.OK || got.FirstBadSeq == nil || *got.FirstBadSeq != firstBad {
		t.Fatalf("got %+v (bad %v), want bad event %d", got, value(got.FirstBadSeq), firstBad)
	}
}

func value(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func TestChainFindsTampering(t *testing.T) {
	database := migrated(t)
	ctx := context.Background()
	m := New(Deps{DB: database})
	if err := m.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	check(t, m, 0, 0)
	var events []Event
	for i := range 700 { // more than a batch
		events = append(events, full(), admin(i))
	}
	write(t, m, events...)
	write(t, m, admin(1)) // a restart goes on with the same chain
	check(t, m, 1401, 0)

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := database.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`create table saved as select * from audit_events`)
	for _, tt := range []struct {
		name, sql string
		bad       int64
	}{
		{"changed column", `update audit_events set decision = 'allowed' where seq = 1201`, 1201},
		{"changed json", `update audit_events set detections = '[]' where seq = 3`, 3},
		{"changed details", `update audit_events set details = '{"z":1}' where seq = 4`, 4},
		{"changed time", `update audit_events set ts = ts + interval '1 microsecond' where seq = 1401`, 1401},
		{"removed", `delete from audit_events where seq = 900`, 900},
		{"removed first", `delete from audit_events where seq <= 2`, 1},
		{"new hash", `update audit_events set hash = prev_hash where seq = 5`, 5},
	} {
		exec(tt.sql)
		t.Log(tt.name)
		check(t, m, 0, tt.bad)
		exec(`delete from audit_events`)
		exec(`insert into audit_events select * from saved`)
	}
	check(t, m, 1401, 0)
}

// Two instances share one database and one chain.
func TestTwoWritersKeepOneChain(t *testing.T) {
	database := migrated(t)
	a, b := New(Deps{DB: database}), New(Deps{DB: database})
	var wg sync.WaitGroup
	for _, m := range []*Module{a, b} {
		wg.Go(func() {
			events := make([]Event, 1200)
			for i := range events {
				events[i] = admin(i)
			}
			write(t, m, events...)
		})
	}
	wg.Wait()
	check(t, a, 2400, 0)
}

func TestPartitionsAndRetention(t *testing.T) {
	database := migrated(t)
	ctx := context.Background()
	clock := &fixedClock{time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC)}
	m := New(Deps{DB: database, Clock: clock, RetentionDays: 60})
	partitions := func() (names []string) {
		t.Helper()
		if err := database.Pool.QueryRow(ctx, `select array_agg(c.relname::text order by c.relname) from pg_inherits i
			join pg_class c on c.oid = i.inhrelid where i.inhparent = 'audit_events'::regclass`).Scan(&names); err != nil {
			t.Fatal(err)
		}
		return names
	}

	write(t, m, admin(1)) // before any partition exists: kept in the default one
	if err := m.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	if got := partitions(); len(got) != 4 || got[0] != "audit_events_default" || got[3] != "audit_events_y2025m03" {
		t.Fatalf("partitions %v", got)
	}
	var home string
	if err := database.Pool.QueryRow(ctx, `select tableoid::regclass::text from audit_events where seq = 1`).Scan(&home); err != nil || home != "audit_events_y2025m01" {
		t.Fatalf("event 1 in %s, %v", home, err)
	}
	for month := range 5 { // February to June
		clock.at = time.Date(2025, time.Month(2+month), 15, 10, 0, 0, 0, time.UTC)
		write(t, m, admin(2), admin(3))
		if err := m.Maintain(ctx); err != nil {
			t.Fatal(err)
		}
		if err := m.Maintain(ctx); err != nil { // nothing more to do
			t.Fatal(err)
		}
		got, err := m.Service().Verify(ctx)
		if err != nil || !got.OK {
			t.Fatalf("after month %d: %+v bad %d, %v", month, got, value(got.FirstBadSeq), err)
		}
	}

	var oldest time.Time
	var first, records int64
	if err := database.Pool.QueryRow(ctx, `select min(ts), min(seq), count(*) filter (where action = 'audit_retention') from audit_events`).Scan(&oldest, &first, &records); err != nil {
		t.Fatal(err)
	}
	// 60 days before 15 June is in April, so March and older are gone.
	if oldest.Before(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)) || first == 1 || records == 0 {
		t.Fatalf("oldest %v, first %d, %d records", oldest, first, records)
	}
	if got := partitions(); got[0] != "audit_events_default" || got[1] != "audit_events_y2025m04" {
		t.Fatalf("partitions %v", got)
	}
	// Removing more than retention did is noticed.
	if _, err := database.Pool.Exec(ctx, `delete from audit_events where seq = $1`, first); err != nil {
		t.Fatal(err)
	}
	check(t, m, 0, 1)
}

// lostReply commits and then reports a failure, once.
type lostReply struct {
	store
	failed bool
}

func (s *lostReply) insert(ctx context.Context, batch []pending) error {
	if err := s.store.insert(ctx, batch); err != nil || s.failed {
		return err
	}
	s.failed = true
	return errors.New("connection reset during commit")
}

// A batch that was committed although the writer was told otherwise is not
// written twice, and does not stop the writer.
func TestRetryAfterLostCommitReply(t *testing.T) {
	database := migrated(t)
	m := New(Deps{DB: database})
	m.writer.store = &lostReply{store: m.writer.store}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.writer.run(ctx)
	}()
	m.Writer().Write(admin(1))
	eventually(t, "first attempt", func() bool { return m.writer.failing.Load() })
	m.Writer().Write(admin(2)) // joins the batch that is tried again
	eventually(t, "recovered", func() bool { return !m.writer.failing.Load() })
	cancel()
	<-done
	check(t, m, 2, 0)
}

// Maintenance behind a long reader gives up, and writing goes on.
func TestMaintenanceDoesNotBlockWriters(t *testing.T) {
	database := migrated(t)
	ctx := context.Background()
	clock := &fixedClock{time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC)}
	m := New(Deps{DB: database, Clock: clock})
	reader, err := database.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Rollback(ctx) }()
	if _, err := reader.Exec(ctx, `select count(*) from audit_events`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := m.Maintain(ctx); err == nil || time.Since(start) > writeTimeout {
		t.Fatalf("after %v: %v", time.Since(start), err)
	}
	write(t, m, admin(1))
	check(t, m, 1, 0)
}
