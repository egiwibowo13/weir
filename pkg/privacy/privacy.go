// Package privacy is the public library wrapper around the Weir privacy engine.
// It detects sensitive data in texts, swaps it for tokens and puts it back. It
// needs no database or server.
package privacy

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"time"

	internal "github.com/egiwibowo13/weir/internal/modules/privacy"
)

// Span is one detection, with byte offsets into the text.
type Span = internal.Span

// ScanResult is what the detectors found. Check Failed: data of a detector that
// did not finish may be missing from Texts.
type ScanResult = internal.ScanResult

// Mapping holds the original value of every token. Keep it as safe as the
// values themselves. It is not safe for concurrent use.
type Mapping = internal.Mapping

// The detector packs.
const (
	PackGlobal    = "global"
	PackIndonesia = "indonesia"
	PackSecrets   = "secrets"
)

const defaultNERTimeout = 500 * time.Millisecond

// Options configures an Engine. The zero value runs every built in detector.
type Options struct {
	// Packs limits the detectors to these packs. Empty means all.
	Packs []string
	// NERURL is the base URL of the Weir NER service, which finds names,
	// organizations and addresses. Empty leaves them undetected.
	NERURL string
	// NERTimeout bounds one call to the NER service. Zero means 500 ms.
	NERTimeout time.Duration
	// Secret makes the tokens. The same secret gives the same token for the
	// same value. Empty means a random one for this Engine.
	Secret []byte
}

// Engine scans, tokenizes and restores texts. It is safe for concurrent use.
type Engine struct {
	scanner   internal.Engine
	tokenizer internal.Tokenizer
	secret    []byte
}

// ErrUnknownPack is returned for a detector pack that does not exist.
var ErrUnknownPack = errors.New("privacy: unknown detector pack")

// NewEngine builds an Engine.
func NewEngine(opts Options) (*Engine, error) {
	for _, pack := range opts.Packs {
		if !slices.Contains([]string{PackGlobal, PackIndonesia, PackSecrets}, pack) {
			return nil, ErrUnknownPack
		}
	}
	if opts.NERTimeout <= 0 {
		opts.NERTimeout = defaultNERTimeout
	}
	detectors := internal.StandardDetectors(opts.NERURL, opts.NERTimeout)
	if len(opts.Packs) > 0 {
		detectors = slices.DeleteFunc(detectors, func(d internal.Detector) bool {
			// The NER service is chosen by its URL, not by a pack.
			return d.Pack() != "ner" && !slices.Contains(opts.Packs, d.Pack())
		})
	}
	secret := slices.Clone(opts.Secret)
	if len(secret) == 0 {
		secret = make([]byte, 32)
		_, _ = rand.Read(secret) // never fails
	}
	return &Engine{internal.NewEngine(detectors, internal.DefaultTimeout), internal.NewTokenizer(), secret}, nil
}

// Scan runs the detectors on every text. It returns an error only when ctx
// ends.
func (e *Engine) Scan(ctx context.Context, texts []string) (ScanResult, error) {
	return e.scanner.Scan(ctx, texts)
}

// Tokenize replaces the spans of text, as Scan returns them, with tokens and
// adds them to m, which must not be nil.
func (e *Engine) Tokenize(text string, spans []Span, m Mapping) string {
	return e.tokenizer.Tokenize(text, spans, e.secret, m)
}

// Restore puts the values of m back into text. Tokens that m does not hold are
// left as they are and returned.
func (e *Engine) Restore(text string, m Mapping) (string, []string) {
	return e.tokenizer.Restore(text, m)
}
