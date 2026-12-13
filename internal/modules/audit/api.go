// Package audit writes and verifies the audit trail.
package audit

import "github.com/google/uuid"

// Service is the only surface other modules may use.
type Service interface{}

// Writer records audit events. Write never blocks the caller.
type Writer interface {
	Write(ev Event)
}

// Event is one audit record. It carries identifiers, types and counts only,
// never content, values or credentials.
type Event struct {
	Kind       string // KindAdmin, or a request event
	AdminID    *uuid.UUID
	Action     string
	TargetType string
	TargetID   string
}

// KindAdmin marks an administrative action.
const KindAdmin = "admin"
