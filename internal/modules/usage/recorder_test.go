package usage

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/usage/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

type fixedClock struct{ at time.Time }

func (c *fixedClock) Now() time.Time { return c.at }

// usageFixture makes the rows that usage_daily refers to.
func usageFixture(t *testing.T) (database *db.DB, key, app, model uuid.UUID) {
	t.Helper()
	database = dbtest.Start(t)
	ctx := context.Background()
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	project, provider := uuid.New(), uuid.New()
	key, app, model = uuid.New(), uuid.New(), uuid.New()
	for _, insert := range []struct {
		sql  string
		args []any
	}{
		{`insert into projects (id, name) values ($1, 'p')`, []any{project}},
		{`insert into applications (id, project_id, name, mode, token_secret_enc) values ($1, $2, 'a', 'balanced', '\x00')`, []any{app, project}},
		{`insert into api_keys (id, application_id, name, kind, prefix, last4, key_hash) values ($1, $2, 'k', 'test', 'wr_test_0000', '0000', '\x01')`, []any{key, app}},
		{`insert into providers (id, slug, kind) values ($1, 'p', 'openai')`, []any{provider}},
		{`insert into models (id, slug, provider_id, provider_model, display_name) values ($1, 'm', $2, 'v', 'M')`, []any{model, provider}},
	} {
		if _, err := database.Pool.Exec(ctx, insert.sql, insert.args...); err != nil {
			t.Fatal(err)
		}
	}
	return database, key, app, model
}

func dailyUsage(t *testing.T, database *db.DB) []dbgen.UsageDaily {
	t.Helper()
	rows, err := dbgen.New(database.Pool).ListDailyUsage(context.Background(), dbgen.ListDailyUsageParams{
		FromDay: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), ToDay: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestRecorder(t *testing.T) {
	ctx := context.Background()
	database, key, app, model := usageFixture(t)
	clock := &fixedClock{at: time.Date(2026, 12, 14, 23, 59, 0, 0, time.UTC)}
	r := New(Deps{DB: database, Clock: clock}).recorder
	record := func(decision string, in, out int, cost string) {
		r.Record(Record{
			APIKeyID: key, ApplicationID: app, ModelID: model, Decision: decision,
			TokensIn: in, TokensOut: out, CostUSD: decimal.RequireFromString(cost),
		})
	}

	record("allowed", 10, 20, "0.5")
	record(DecisionMasked, 1, 2, "0.25")
	record(DecisionKeptLocal, 0, 0, "0")
	if !r.flush(ctx) {
		t.Fatal("flush failed")
	}
	// A later flush adds to the row, and a new day starts a new one.
	record(DecisionBlocked, 0, 0, "0")
	record(DecisionRateLimited, 0, 0, "0")
	clock.at = clock.at.Add(2 * time.Minute)
	record("error", 3, 4, "0")
	if !r.flush(ctx) {
		t.Fatal("flush failed")
	}

	rows := dailyUsage(t, database)
	if len(rows) != 2 {
		t.Fatalf("%d rows", len(rows))
	}
	first, second := rows[0], rows[1]
	if first.Day.Format(time.DateOnly) != "2026-12-14" || second.Day.Format(time.DateOnly) != "2026-12-15" {
		t.Errorf("days %v %v", first.Day, second.Day)
	}
	if first.Requests != 5 || first.TokensIn != 11 || first.TokensOut != 22 || first.Masked != 1 || first.KeptLocal != 1 ||
		first.Blocked != 1 || first.RateLimited != 1 || !first.CostUsd.Equal(decimal.RequireFromString("0.75")) ||
		first.ApplicationID != app || first.ApiKeyID != key || first.ModelID != model {
		t.Errorf("%+v", first)
	}
	if second.Requests != 1 || second.TokensIn != 3 || second.TokensOut != 4 || second.Masked+second.Blocked != 0 {
		t.Errorf("%+v", second)
	}
}

func TestRecorderKeepsWhatCannotBeWritten(t *testing.T) {
	ctx := context.Background()
	database, key, app, model := usageFixture(t)
	r := New(Deps{DB: database, Clock: &fixedClock{at: time.Now()}}).recorder
	record := func(model uuid.UUID) {
		r.Record(Record{APIKeyID: key, ApplicationID: app, ModelID: model, TokensIn: 1})
	}
	exec := func(sql string) {
		if _, err := database.Pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}

	record(model)
	exec(`alter table usage_daily rename to usage_daily_gone`)
	if r.flush(ctx) {
		t.Fatal("flush did not fail")
	}
	record(model)
	exec(`alter table usage_daily_gone rename to usage_daily`)
	// A row of a model that is gone is dropped, and does not hold up the rest.
	record(uuid.New())
	if !r.flush(ctx) {
		t.Fatal("flush failed")
	}
	rows := dailyUsage(t, database)
	if len(rows) != 1 || rows[0].Requests != 2 || rows[0].TokensIn != 2 || len(r.pending) != 0 {
		t.Errorf("%+v, %d pending", rows, len(r.pending))
	}
}

func TestRecorderRuns(t *testing.T) {
	database, key, app, model := usageFixture(t)
	r := New(Deps{DB: database, Clock: &fixedClock{at: time.Now()}}).recorder
	r.interval = 20 * time.Millisecond
	record := func(failed bool) {
		r.Record(Record{APIKeyID: key, ApplicationID: app, ModelID: model, CheckFailed: failed})
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.run(ctx)
	}()

	record(true)
	record(true)
	for deadline := time.Now().Add(5 * time.Second); len(dailyUsage(t, database)) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("nothing was written at the interval")
		}
	}
	// What is recorded right before shutdown is written too.
	record(true)
	cancel()
	<-done
	if rows := dailyUsage(t, database); len(rows) != 1 || rows[0].Requests != 3 {
		t.Errorf("%+v", rows)
	}
	var alerts int
	if err := database.Pool.QueryRow(context.Background(), `select count(*) from alerts where kind = $1`, alertCheckFailed).Scan(&alerts); err != nil || alerts != 1 {
		t.Errorf("%d alerts, %v", alerts, err)
	}
}
