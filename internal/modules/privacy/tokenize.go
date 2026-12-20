package privacy

import (
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"unicode"

	"github.com/egiwibowo13/weir/internal/modules/privacy/detectors"
)

const (
	tokenHex     = 8  // hex characters of the hash in a token
	tokenHexLong = 12 // used for a value whose short token is taken

	// minNumber is the fewest digits or letters a number needs before two ways
	// of writing it count as one value. A shorter one is a piece of a number.
	minNumber = 8
)

type tokenizer struct{}

// NewTokenizer returns the Tokenizer of Weir.
func NewTokenizer() Tokenizer { return tokenizer{} }

// Tokenize implements Tokenizer.
func (tokenizer) Tokenize(text string, spans []Span, secret []byte, m Mapping) string {
	return replace(text, spans, func(kind, value string) string {
		return tokenFor(kind, value, secret, m)
	})
}

// Mask replaces every span with its type, such as [EMAIL]. It cannot be undone.
func Mask(text string, spans []Span) string {
	return replace(text, spans, func(kind, _ string) string { return "[" + kind + "]" })
}

// What Hide does with the spans of a type. Any other answer leaves them as they are.
const (
	HideTokenize = "tokenize"
	HideMask     = "mask"
)

// Hide rewrites the spans of text, one type at a time: how says HideTokenize
// to swap a value for a token, HideMask to swap it for its type, and anything
// else to leave it. Tokens are made with secret and recorded in m.
func Hide(text string, spans []Span, how func(kind string) string, secret []byte, m Mapping) string {
	return replace(text, spans, func(kind, value string) string {
		switch how(kind) {
		case HideTokenize:
			return tokenFor(kind, value, secret, m)
		case HideMask:
			return "[" + kind + "]"
		default:
			return value
		}
	})
}

// replace rewrites the spans of text from left to right. Of spans that overlap,
// the later one covers only what is left, so no byte of a span stays.
func replace(text string, spans []Span, with func(kind, value string) string) string {
	spans = slices.Clone(spans)
	slices.SortStableFunc(spans, func(a, b Span) int { return cmp.Compare(a.Start, b.Start) })
	var out strings.Builder
	done := 0
	for _, s := range spans {
		start, end := max(s.Start, done), min(s.End, len(text))
		if start >= end {
			continue
		}
		out.WriteString(text[done:start])
		out.WriteString(with(s.Type, text[start:end]))
		done = end
	}
	out.WriteString(text[done:])
	return out.String()
}

// tokenFor returns the token of a value and records it in m. Ways of writing
// one value share a token, and m keeps the way seen first.
func tokenFor(kind, value string, secret []byte, m Mapping) string {
	normal := normalizeValue(kind, value)
	input := kind + "\x00" + normal
	size := tokenHex
	for attempt := 0; ; attempt++ {
		mac := hmac.New(sha256.New, secret)
		mac.Write([]byte(input))
		token := "<<" + kind + "_" + hex.EncodeToString(mac.Sum(nil))[:size] + ">>"
		old, taken := m[token]
		if !taken {
			m[token] = value
			return token
		}
		if normalizeValue(kind, old) == normal {
			return token
		}
		// Another value has this token. Take the long one, and in the unlikely
		// case that this is taken too, hash again.
		if attempt > 0 {
			input += "\x00"
		}
		size = tokenHexLong
	}
}

// normalizeValue returns the form of a value that its token is made from
// (plan 8.5). Types without a rule, secrets among them, are taken as written.
func normalizeValue(kind, value string) string {
	plain := rewrite(value, true).text // look alikes replaced, invisible removed
	switch kind {
	case "EMAIL":
		return strings.ToLower(strings.TrimSpace(plain))
	case "PERSON", "ORG", "ADDRESS":
		return strings.ToLower(strings.Join(strings.Fields(plain), " "))
	case "PHONE":
		if number := detectors.NormalizePhone(plain); len(number) > minNumber {
			return number
		}
	case "CREDIT_CARD", "IBAN", "ID_NIK", "ID_NPWP", "ID_KK", "ID_BPJS", "ID_BANK_ACCOUNT":
		number := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) || r == '.' || r == '-' {
				return -1
			}
			return unicode.ToUpper(r)
		}, plain)
		if len(number) >= minNumber {
			return number
		}
	}
	return value
}
