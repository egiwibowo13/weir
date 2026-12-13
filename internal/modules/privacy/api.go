// Package privacy detects, classifies, tokenizes and masks sensitive data.
package privacy

import (
	"context"
	"errors"

	"github.com/weirhq/weir/internal/modules/privacy/detectors"
)

// Span is one detection, with byte offsets into the scanned text.
type Span = detectors.Span

// Detector finds one type of sensitive data.
type Detector = detectors.Detector

// ScanResult is what the active detectors found.
type ScanResult struct {
	// Texts holds, for every scanned text, its spans in text order and without
	// overlaps.
	Texts [][]Span
	// Nested holds, per text, what was found inside a longer span of Texts, such
	// as a secret inside a URL. Classification and policy count these too;
	// tokenizing or masking the span in Texts already covers them.
	Nested [][]Span
	// Failed lists the detectors that did not finish. Their data may be missing
	// from Texts, so the caller applies the fail open or fail closed rule of
	// the privacy mode.
	Failed []string
}

// Engine runs the active detectors.
type Engine interface {
	// Scan returns an error only when ctx ends.
	Scan(ctx context.Context, texts []string) (ScanResult, error)
}

// Service is the only surface other modules may use.
type Service interface {
	Engine
}

var errDetectorPanic = errors.New("privacy: detector panicked")
