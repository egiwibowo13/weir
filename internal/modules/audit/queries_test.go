package audit

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/weirhq/weir/internal/modules/audit/dbgen"
	"github.com/weirhq/weir/internal/platform/db/dbtest"
)

// The batch insert uses COPY, which encodes enums and numerics differently from
// ordinary queries, so sqlc cannot prove it works.
func TestInsertAuditEventsCopy(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	queries := dbgen.New(database.Pool)

	mode, class, decision := dbgen.PrivacyModeStrict, dbgen.DataClassRestricted, dbgen.DecisionBlocked
	cost := decimal.RequireFromString("0.000123")
	event := dbgen.InsertAuditEventsParams{
		Seq: 1, ID: "01JFXAMPLE", Ts: time.Now().UTC(), Kind: dbgen.EventKindRequest,
		Mode: &mode, DataClass: &class, Decision: &decision, CostUsd: &cost,
		Detections: []byte(`[{"type":"EMAIL","count":1}]`), OutputDetections: []byte(`[]`),
		MatchedRules: []string{"block_secrets"}, Warnings: []string{},
		PrevHash: make([]byte, 32), Hash: make([]byte, 32),
	}
	empty := event
	empty.Seq, empty.ID, empty.Kind = 2, "01JFXAMPLF", dbgen.EventKindAdmin
	empty.Mode, empty.DataClass, empty.Decision, empty.CostUsd = nil, nil, nil, nil

	n, err := queries.InsertAuditEvents(ctx, []dbgen.InsertAuditEventsParams{event, empty})
	if err != nil || n != 2 {
		t.Fatalf("inserted %d, err %v", n, err)
	}
	rows, err := queries.ListAuditEventsBySeq(ctx, dbgen.ListAuditEventsBySeqParams{FromSeq: 1, MaxRows: 10})
	if err != nil || len(rows) != 2 {
		t.Fatalf("read %d rows, err %v", len(rows), err)
	}
	if *rows[0].DataClass != class || !rows[0].CostUsd.Equal(cost) || rows[1].Mode != nil {
		t.Errorf("unexpected values: %+v", rows)
	}
}
