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
	// Nested holds, per text, what lost to a span of Texts of another type: a
	// secret inside a URL, a second reading of the same number, or a span that
	// only partly overlaps one. Classification and policy count these too.
	// Tokenizing or masking Texts already covers every byte of them, possibly in
	// several pieces.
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

// DataClass is how sensitive data is, from public up to restricted.
type DataClass string

// The data classes, from the lowest.
const (
	ClassPublic       DataClass = "public"
	ClassInternal     DataClass = "internal"
	ClassConfidential DataClass = "confidential"
	ClassRestricted   DataClass = "restricted"
)

// ErrUnknownDataClass is returned for a data class that does not exist.
var ErrUnknownDataClass = errors.New("privacy: unknown data class")

// Classification is the data class of one request and what it was based on.
type Classification struct {
	Class DataClass
	Types []string // detected types, sorted, each once
}

// Classifier decides the data class of a request.
type Classifier interface {
	// Classify returns the highest class of everything in result and of floor,
	// the class the caller asks for at least. An error means the classes set
	// by an admin could not be read, so the request is not classified.
	Classify(ctx context.Context, result ScanResult, floor DataClass) (Classification, error)
}

// Service is the only surface other modules may use.
type Service interface {
	Engine
	Classifier
}

var errDetectorPanic = errors.New("privacy: detector panicked")
