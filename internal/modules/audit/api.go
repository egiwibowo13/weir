// Package audit writes and verifies the audit trail.
package audit

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Service is the only surface other modules may use.
type Service interface {
	Writer
	Verifier
	Trail
}

// Writer records audit events. A full queue delays Write by at most 50 ms,
// after which the event is dropped and counted.
type Writer interface {
	Write(ev Event)
}

// Verifier checks the hash chain.
type Verifier interface {
	Verify(ctx context.Context) (VerifyResult, error)
}

// Trail takes the place of an event before the work it describes is done, so
// that Strict mode can refuse work that could not be recorded.
type Trail interface {
	// Reserve returns ErrUnavailable only when strict is set.
	Reserve(ctx context.Context, strict bool) (Slot, error)
}

// Slot is the place of one event in the queue. Exactly one of Write and Release
// takes effect.
type Slot interface {
	Write(ev Event)
	Release()
}

// ErrUnavailable means that the trail cannot take an event now.
var ErrUnavailable = errors.New("audit: the audit trail is unavailable")

// Detection counts the values of one type that were found.
type Detection struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// Event is one audit record. It carries identifiers, types and counts only,
// never content, values or credentials.
type Event struct {
	Kind string // KindRequest or KindAdmin

	// Request events. Empty and nil fields are left out.
	ApplicationID    *uuid.UUID
	APIKeyID         *uuid.UUID
	EndUserHash      string
	RouteName        string
	ModelID          *uuid.UUID
	ProviderID       *uuid.UUID
	Mode             string
	DataClass        string
	Detections       []Detection
	OutputDetections []Detection
	Decision         string
	MatchedRules     []string
	PolicyVersion    int
	TokensIn         *int
	TokensOut        *int
	CostUSD          *decimal.Decimal
	LatencyWeir      *time.Duration
	LatencyModel     *time.Duration
	StatusCode       int
	ErrorCode        string
	Warnings         []string

	// Admin events.
	AdminID    *uuid.UUID
	Action     string
	TargetType string
	TargetID   string
	Details    map[string]any
}

// Kinds of event.
const (
	KindRequest = "request"
	KindAdmin   = "admin"
)

// ActionRetention is the admin event that records which events were deleted for
// their age, so that the rest of the chain can still be verified.
const ActionRetention = "audit_retention"

// VerifyResult says whether the chain is whole.
type VerifyResult struct {
	OK      bool  `json:"ok"`
	Checked int64 `json:"checked"`
	// FirstBadSeq is the first event that is missing or was changed.
	FirstBadSeq *int64 `json:"first_bad_seq"`
}

// Directory names what events refer to. It is implemented outside this module,
// as every module may use audit and audit may not depend on them.
type Directory interface {
	// Names looks up what it can. An ID it does not know is left out. With an
	// error, the names found so far are still returned.
	Names(ctx context.Context, refs Refs) (Names, error)
}

// Refs lists what a set of events refers to, without repeats.
type Refs struct {
	Applications []uuid.UUID
	APIKeys      []uuid.UUID
	Admins       []uuid.UUID
	Models       []uuid.UUID
	Providers    []uuid.UUID
}

// Names holds display names by ID.
type Names struct {
	Applications map[uuid.UUID]string
	APIKeys      map[uuid.UUID]string
	Admins       map[uuid.UUID]string
	Models       map[uuid.UUID]string
	Providers    map[uuid.UUID]string
}

// RetentionSource tells how many days of events to keep, zero for all. The
// settings module implements it.
type RetentionSource interface {
	RetentionDays(ctx context.Context) (int, error)
}
