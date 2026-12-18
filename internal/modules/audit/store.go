package audit

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/oklog/ulid/v2"
	"github.com/shopspring/decimal"

	"github.com/egiwibowo13/weir/internal/modules/audit/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// pending is an event with what was fixed when it was queued.
type pending struct {
	Event
	id string
	at time.Time
}

func newPending(ev Event, now time.Time) pending {
	return pending{Event: ev, id: ulid.Make().String(), at: now}
}

// store is what the writer needs from the database.
type store interface {
	insert(ctx context.Context, batch []pending) error
}

type dbStore struct{ db *db.DB }

func (s dbStore) insert(ctx context.Context, batch []pending) error {
	if s.db == nil {
		return errors.New("audit: no database")
	}
	return s.db.WithTx(ctx, func(tx pgx.Tx) error {
		if err := lockChain(ctx, tx); err != nil {
			return err
		}
		queries := dbgen.New(tx)
		fresh, err := notStored(ctx, queries, batch)
		if err != nil || len(fresh) == 0 {
			return err
		}
		return appendEvents(ctx, queries, fresh)
	})
}

// lockChain is the first thing a transaction that extends the chain does. It
// reads the head after the lock, which needs read committed.
func lockChain(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `set transaction isolation level read committed`); err != nil {
		return fmt.Errorf("audit: isolation: %w", err)
	}
	if err := dbgen.New(tx).LockAuditChain(ctx); err != nil {
		return fmt.Errorf("audit: lock chain: %w", err)
	}
	return nil
}

// notStored leaves out events that are in the chain already. A commit can
// succeed on the server while the client is told that it failed, and the batch
// is then tried again.
func notStored(ctx context.Context, queries *dbgen.Queries, batch []pending) ([]pending, error) {
	ids := make([]string, len(batch))
	since := batch[0].at
	for i, p := range batch {
		ids[i] = p.id
		if p.at.Before(since) {
			since = p.at
		}
	}
	// A stored time is never earlier than the time of queueing.
	stored, err := queries.ListStoredEventIDs(ctx, dbgen.ListStoredEventIDsParams{Ids: ids, Since: since.UTC().Truncate(time.Microsecond)})
	if err != nil {
		return nil, fmt.Errorf("audit: look up events: %w", err)
	}
	if len(stored) == 0 {
		return batch, nil
	}
	have := make(map[string]bool, len(stored))
	for _, id := range stored {
		have[id] = true
	}
	var out []pending
	for _, p := range batch {
		if !have[p.id] {
			out = append(out, p)
		}
	}
	return out, nil
}

// appendEvents extends the chain. The caller holds the chain lock.
func appendEvents(ctx context.Context, queries *dbgen.Queries, batch []pending) error {
	head, err := queries.GetLastChainLink(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		head = dbgen.GetLastChainLinkRow{Hash: zeroHash}
	} else if err != nil {
		return fmt.Errorf("audit: read chain head: %w", err)
	}
	rows := make([]dbgen.InsertAuditEventsParams, 0, len(batch))
	for _, p := range batch {
		row, err := toRow(p)
		if err != nil {
			return err
		}
		// Time never goes back along the chain, so that deleting old months
		// removes a prefix of it.
		if row.Ts.Before(head.Ts) {
			row.Ts = head.Ts
		}
		row.Seq, row.PrevHash = head.Seq+1, head.Hash
		if row.Hash, err = chainHash(dbgen.AuditEvent(row)); err != nil {
			return err
		}
		head = dbgen.GetLastChainLinkRow{Seq: row.Seq, Ts: row.Ts, Hash: row.Hash}
		rows = append(rows, row)
	}
	if _, err := queries.InsertAuditEvents(ctx, rows); err != nil {
		return fmt.Errorf("audit: insert events: %w", err)
	}
	return nil
}

// toRow converts an event. Text that Postgres would refuse is cleaned, as one
// bad event must not stop the writer.
func toRow(p pending) (dbgen.InsertAuditEventsParams, error) {
	ev := p.Event
	row := dbgen.InsertAuditEventsParams{
		ID: p.id, Ts: p.at.UTC().Truncate(time.Microsecond), Kind: dbgen.EventKindRequest,
		ApplicationID: ev.ApplicationID, ApiKeyID: ev.APIKeyID, RoutedModelID: ev.ModelID, ProviderID: ev.ProviderID,
		AdminID:     ev.AdminID,
		EndUserHash: text(ev.EndUserHash), RouteName: text(ev.RouteName), ErrorCode: text(ev.ErrorCode),
		Action: text(ev.Action), TargetType: text(ev.TargetType), TargetID: text(ev.TargetID),
		MatchedRules: texts(ev.MatchedRules), Warnings: texts(ev.Warnings),
		PolicyVersion: number(ev.PolicyVersion), StatusCode: number(ev.StatusCode),
		TokensIn: optional(ev.TokensIn), TokensOut: optional(ev.TokensOut),
		LatencyWeirMs: millis(ev.LatencyWeir), LatencyModelMs: millis(ev.LatencyModel),
	}
	if ev.Kind == KindAdmin {
		row.Kind = dbgen.EventKindAdmin
	}
	if mode := dbgen.PrivacyMode(ev.Mode); mode == dbgen.PrivacyModeMonitor || mode == dbgen.PrivacyModeBalanced || mode == dbgen.PrivacyModeStrict {
		row.Mode = &mode
	}
	switch class := dbgen.DataClass(ev.DataClass); class {
	case dbgen.DataClassPublic, dbgen.DataClassInternal, dbgen.DataClassConfidential, dbgen.DataClassRestricted:
		row.DataClass = &class
	}
	switch decision := dbgen.Decision(ev.Decision); decision {
	case dbgen.DecisionAllowed, dbgen.DecisionMasked, dbgen.DecisionKeptLocal, dbgen.DecisionBlocked,
		dbgen.DecisionLoggedOnly, dbgen.DecisionRateLimited, dbgen.DecisionBudgetBlocked, dbgen.DecisionError:
		row.Decision = &decision
	}
	if ev.CostUSD != nil {
		cost := decimal.Min(ev.CostUSD.Round(6), maxCost) // what the column holds
		row.CostUsd = &cost
	}
	var err error
	if row.Detections, err = detections(ev.Detections); err != nil {
		return row, err
	}
	if row.OutputDetections, err = detections(ev.OutputDetections); err != nil {
		return row, err
	}
	if len(ev.Details) > 0 {
		if row.Details, err = json.Marshal(ev.Details); err != nil {
			return row, fmt.Errorf("audit: encode details: %w", err)
		}
	}
	return row, nil
}

var maxCost = decimal.RequireFromString("99999999.999999")

func clean(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
}

func text(s string) *string {
	if s = clean(s); s == "" {
		return nil
	}
	return &s
}

func texts(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = clean(s)
	}
	return out
}

func number(n int) *int32 {
	if n == 0 {
		return nil
	}
	return optional(&n)
}

func optional(n *int) *int32 {
	if n == nil {
		return nil
	}
	out := int32(min(max(*n, 0), 1<<31-1))
	return &out
}

func millis(d *time.Duration) *int32 {
	if d == nil {
		return nil
	}
	n := int(d.Milliseconds())
	return optional(&n)
}

func detections(list []Detection) ([]byte, error) {
	if len(list) == 0 {
		return []byte("[]"), nil
	}
	cleaned := make([]Detection, len(list))
	for i, d := range list {
		cleaned[i] = Detection{Type: clean(d.Type), Count: d.Count}
	}
	data, err := json.Marshal(cleaned)
	if err != nil {
		return nil, fmt.Errorf("audit: encode detections: %w", err)
	}
	return data, nil
}

// retentionDetails is what an audit_retention event records.
func retentionDetails(lastSeq int64, lastHash []byte, days int) map[string]any {
	return map[string]any{"last_seq": lastSeq, "last_hash": hex.EncodeToString(lastHash), "retention_days": days}
}
