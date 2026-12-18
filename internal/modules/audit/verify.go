package audit

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

const verifyPage = 1000

// verify walks the chain from the oldest event. It finds events that were
// changed, removed or added. It cannot tell that the newest events were cut off,
// as nothing after them points back.
func verify(ctx context.Context, database *db.DB) (VerifyResult, error) {
	if database == nil {
		return VerifyResult{}, errors.New("audit: no database")
	}
	// One snapshot, so that events written or deleted meanwhile do not show up
	// as gaps.
	tx, err := database.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return VerifyResult{}, fmt.Errorf("audit: verify: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }() // read only

	queries := dbgen.New(tx)
	var result VerifyResult
	var first, previous *dbgen.AuditEvent
	deleted := map[int64]string{} // last_seq to last_hash of retention events
	page := dbgen.ListAuditEventsAfterParams{AfterTs: time.Time{}, MaxRows: verifyPage}
	bad := func(seq int64) { result.FirstBadSeq = &seq }

walk:
	for {
		rows, err := queries.ListAuditEventsAfter(ctx, page)
		if err != nil {
			return VerifyResult{}, fmt.Errorf("audit: verify: %w", err)
		}
		for _, row := range rows {
			if previous != nil {
				if row.Seq != previous.Seq+1 {
					bad(previous.Seq + 1)
					break walk
				}
				if !bytes.Equal(row.PrevHash, previous.Hash) {
					bad(row.Seq)
					break walk
				}
			}
			hash, err := chainHash(row)
			if err != nil || !bytes.Equal(hash, row.Hash) {
				bad(row.Seq)
				break walk
			}
			if lastSeq, lastHash, ok := retained(row); ok {
				deleted[lastSeq] = lastHash
			}
			if first == nil {
				first = &row
			}
			previous = &row
			result.Checked++
		}
		if len(rows) < verifyPage {
			break
		}
		page.AfterTs, page.AfterSeq = previous.Ts, previous.Seq
	}

	// The oldest event starts the chain, or follows what retention deleted. The
	// record of a deletion comes later, so this is only known when the walk got
	// that far.
	if first != nil && (first.Seq != 1 || !bytes.Equal(first.PrevHash, zeroHash)) {
		want, known := deleted[first.Seq-1]
		if (!known || want != hex.EncodeToString(first.PrevHash)) && result.FirstBadSeq == nil {
			bad(1)
		}
	}
	result.OK = result.FirstBadSeq == nil
	return result, nil
}

// retained reads a retention event.
func retained(row dbgen.AuditEvent) (lastSeq int64, lastHash string, ok bool) {
	if row.Kind != dbgen.EventKindAdmin || row.Action == nil || *row.Action != ActionRetention {
		return 0, "", false
	}
	var details struct {
		LastSeq  int64  `json:"last_seq"`
		LastHash string `json:"last_hash"`
	}
	if json.Unmarshal(row.Details, &details) != nil {
		return 0, "", false
	}
	return details.LastSeq, details.LastHash, true
}
