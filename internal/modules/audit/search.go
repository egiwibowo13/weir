package audit

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/oklog/ulid/v2"

	"github.com/egiwibowo13/weir/internal/modules/audit/dbgen"
)

var errEventNotFound = errors.New("audit: event not found")

// filter selects events. Nil fields select everything.
type filter struct {
	applicationID *uuid.UUID
	dataClass     *dbgen.DataClass
	decision      *dbgen.Decision
	search        *string // start of an event ID, or part of a rule name
	from, to      time.Time
}

// position is a place in the list, which runs from new to old.
type position struct {
	ts  time.Time
	seq int64
}

// Bounds that no event reaches.
var (
	firstTime = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	lastTime  = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
)

func newest() position { return position{ts: lastTime, seq: math.MaxInt64} }

func (p position) cursor() string {
	return base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%d.%d", p.ts.UnixMicro(), p.seq))
}

func parseCursor(cursor string) (position, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return position{}, false
	}
	ts, seq, ok := strings.Cut(string(raw), ".")
	micros, errTS := strconv.ParseInt(ts, 10, 64)
	n, errSeq := strconv.ParseInt(seq, 10, 64)
	p := position{ts: time.UnixMicro(micros).UTC(), seq: n}
	if !ok || errTS != nil || errSeq != nil || p.ts.Before(firstTime) || p.ts.After(lastTime) {
		return position{}, false
	}
	return p, true
}

// search returns up to limit events older than after, and where the next page
// starts when there is one.
func (m *Module) search(ctx context.Context, f filter, after position, limit int) ([]dbgen.AuditEvent, *position, error) {
	if m.deps.DB == nil {
		return nil, nil, errors.New("audit: no database")
	}
	rows, err := matching(ctx, dbgen.New(m.deps.DB.Pool), f, after, int32(limit)+1)
	if err != nil {
		return nil, nil, fmt.Errorf("audit: search events: %w", err)
	}
	if len(rows) <= limit {
		return rows, nil, nil
	}
	last := rows[limit-1]
	return rows[:limit], &position{ts: last.Ts, seq: last.Seq}, nil
}

// matching runs the query that fits the search. A whole event ID is looked up
// by its index, anything shorter is compared with every event.
func matching(ctx context.Context, q *dbgen.Queries, f filter, after position, maxRows int32) ([]dbgen.AuditEvent, error) {
	if f.search != nil {
		if id, err := ulid.ParseStrict(*f.search); err == nil {
			return q.SearchAuditEventByID(ctx, dbgen.SearchAuditEventByIDParams{
				ID: id.String(), FromTs: f.from, ToTs: f.to, BeforeTs: after.ts, BeforeSeq: after.seq,
				ApplicationID: f.applicationID, DataClass: f.dataClass, Decision: f.decision,
			})
		}
	}
	return q.SearchAuditEvents(ctx, dbgen.SearchAuditEventsParams{
		FromTs: f.from, ToTs: f.to, BeforeTs: after.ts, BeforeSeq: after.seq,
		ApplicationID: f.applicationID, DataClass: f.dataClass, Decision: f.decision, Search: f.search,
		MaxRows: maxRows,
	})
}

func (m *Module) event(ctx context.Context, id string) (dbgen.AuditEvent, error) {
	if m.deps.DB == nil {
		return dbgen.AuditEvent{}, errors.New("audit: no database")
	}
	row, err := dbgen.New(m.deps.DB.Pool).GetAuditEvent(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, errEventNotFound
	}
	if err != nil {
		return row, fmt.Errorf("audit: get event: %w", err)
	}
	return row, nil
}

// eventView is one row of the Activity list.
type eventView struct {
	ID            string      `json:"id"`
	Seq           int64       `json:"seq"`
	TS            time.Time   `json:"ts"`
	Kind          string      `json:"kind"`
	ApplicationID *uuid.UUID  `json:"application_id"`
	Application   *string     `json:"application"`
	DataClass     *string     `json:"data_class"`
	Decision      *string     `json:"decision"`
	Detections    []Detection `json:"detections"`
	MatchedRules  []string    `json:"matched_rules"`
	Model         *string     `json:"model"`
	Action        *string     `json:"action"`
	TargetType    *string     `json:"target_type"`
	TargetID      *string     `json:"target_id"`
	Admin         *string     `json:"admin"`
}

// eventDetail is everything recorded about one event. The details of admin
// events are not part of it.
type eventDetail struct {
	eventView
	APIKeyID         *uuid.UUID  `json:"api_key_id"`
	APIKey           *string     `json:"api_key"`
	EndUserHash      *string     `json:"end_user_hash"`
	RouteName        *string     `json:"route_name"`
	Provider         *string     `json:"provider"`
	Mode             *string     `json:"mode"`
	OutputDetections []Detection `json:"output_detections"`
	PolicyVersion    *int32      `json:"policy_version"`
	TokensIn         *int32      `json:"tokens_in"`
	TokensOut        *int32      `json:"tokens_out"`
	CostUSD          *string     `json:"cost_usd"`
	LatencyWeirMs    *int32      `json:"latency_weir_ms"`
	LatencyModelMs   *int32      `json:"latency_model_ms"`
	StatusCode       *int32      `json:"status_code"`
	ErrorCode        *string     `json:"error_code"`
	Warnings         []string    `json:"warnings"`
	PrevHash         string      `json:"prev_hash"`
	Hash             string      `json:"hash"`
}

// describe turns stored rows into their full form, with names. A failed name
// lookup is logged and leaves names empty, as the trail stays readable.
func (m *Module) describe(ctx context.Context, rows []dbgen.AuditEvent) ([]eventDetail, error) {
	var names Names
	if m.names != nil && len(rows) > 0 {
		var err error
		if names, err = m.names.Names(ctx, refsOf(rows)); err != nil {
			m.logger.WarnContext(ctx, "audit event names could not be read", slog.String("error", err.Error()))
		}
	}
	out := make([]eventDetail, len(rows))
	for i, row := range rows {
		d := eventDetail{
			eventView: eventView{
				ID: row.ID, Seq: row.Seq, TS: row.Ts.UTC(), Kind: string(row.Kind),
				ApplicationID: row.ApplicationID, Application: named(names.Applications, row.ApplicationID),
				DataClass: str(row.DataClass), Decision: str(row.Decision),
				MatchedRules: list(row.MatchedRules), Model: named(names.Models, row.RoutedModelID),
				Action: row.Action, TargetType: row.TargetType, TargetID: row.TargetID,
				Admin: named(names.Admins, row.AdminID),
			},
			APIKeyID: row.ApiKeyID, APIKey: named(names.APIKeys, row.ApiKeyID),
			EndUserHash: row.EndUserHash, RouteName: row.RouteName,
			Provider: named(names.Providers, row.ProviderID), Mode: str(row.Mode),
			PolicyVersion: row.PolicyVersion, TokensIn: row.TokensIn, TokensOut: row.TokensOut,
			LatencyWeirMs: row.LatencyWeirMs, LatencyModelMs: row.LatencyModelMs,
			StatusCode: row.StatusCode, ErrorCode: row.ErrorCode, Warnings: list(row.Warnings),
			PrevHash: hex.EncodeToString(row.PrevHash), Hash: hex.EncodeToString(row.Hash),
		}
		if row.CostUsd != nil {
			cost := row.CostUsd.StringFixed(6)
			d.CostUSD = &cost
		}
		var err error
		if d.Detections, err = readDetections(row.Detections); err != nil {
			return nil, err
		}
		if d.OutputDetections, err = readDetections(row.OutputDetections); err != nil {
			return nil, err
		}
		out[i] = d
	}
	return out, nil
}

// refsOf collects each reference of the rows once.
func refsOf(rows []dbgen.AuditEvent) Refs {
	var refs Refs
	seen := map[uuid.UUID]bool{}
	add := func(to *[]uuid.UUID, id *uuid.UUID) {
		if id != nil && !seen[*id] {
			seen[*id] = true
			*to = append(*to, *id)
		}
	}
	for _, row := range rows {
		add(&refs.Applications, row.ApplicationID)
		add(&refs.APIKeys, row.ApiKeyID)
		add(&refs.Admins, row.AdminID)
		add(&refs.Models, row.RoutedModelID)
		add(&refs.Providers, row.ProviderID)
	}
	return refs
}

// readDetections keeps the type and count only, whatever else is stored.
func readDetections(raw []byte) ([]Detection, error) {
	var out []Detection
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, fmt.Errorf("audit: decode detections: %w", err)
		}
	}
	return list(out), nil
}

func named(names map[uuid.UUID]string, id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	name, ok := names[*id]
	if !ok {
		return nil
	}
	return &name
}

func str[T ~string](v *T) *string {
	if v == nil {
		return nil
	}
	s := string(*v)
	return &s
}

// list makes a nil slice encode as an empty array.
func list[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}
