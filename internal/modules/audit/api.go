// Package audit writes and verifies the audit trail.
package audit

// Service is the only surface other modules may use.
type Service interface{}

// Writer records audit events. Events carry types and counts only.
type Writer interface{}
