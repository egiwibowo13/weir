// Package detectors holds the built in detectors of the privacy module.
package detectors

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PackGlobal is the detector pack that applies everywhere.
const PackGlobal = "global"

// Span is one detection. Start and End are byte offsets into the UTF 8 text,
// End is exclusive.
type Span struct {
	Type       string
	Start, End int
	Score      float64
}

// Detector finds one type of sensitive data.
type Detector interface {
	ID() string   // "EMAIL"
	Pack() string // "global"
	Detect(ctx context.Context, text string) ([]Span, error)
}

// Scores decide which of two overlapping spans is kept. A value that can hold
// another one (a URL holding an email) scores higher than what it holds.
const (
	scoreURL   = 1.0
	scoreIBAN  = 0.98
	scoreCard  = 0.95
	scoreEmail = 0.95
	scoreIP    = 0.9
	scorePhone = 0.75
)

type match struct {
	start, end int
	score      float64
}

// addApart adds the matches of found that overlap none of kept. Both lists are
// in text order without overlaps of their own, so one pass is enough.
func addApart(kept, found []match) []match {
	out := make([]match, 0, len(kept)+len(found))
	i := 0
	for _, f := range found {
		for i < len(kept) && kept[i].end <= f.start {
			out = append(out, kept[i])
			i++
		}
		if i == len(kept) || kept[i].start >= f.end {
			out = append(out, f)
		}
	}
	return append(out, kept[i:]...)
}

// mentions reports whether the text holds any of the lower case words. Patterns
// that need one of them are slow, so this is checked first.
func mentions(text string, words ...string) bool {
	lower := strings.ToLower(text)
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(lower, w) })
}

type detector struct {
	id, pack string
	find     func(text string) []match
}

func (d detector) ID() string   { return d.id }
func (d detector) Pack() string { return d.pack }

// Detect implements Detector.
func (d detector) Detect(ctx context.Context, text string) ([]Span, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var out []Span
	for _, m := range d.find(text) {
		out = append(out, Span{Type: d.id, Start: m.start, End: m.end, Score: m.score})
	}
	return out, ctx.Err()
}

// Global returns the detectors of the global pack.
func Global() []Detector {
	return []Detector{
		detector{"EMAIL", PackGlobal, findEmails},
		detector{"PHONE", PackGlobal, findPhones},
		detector{"CREDIT_CARD", PackGlobal, findCards},
		detector{"IBAN", PackGlobal, findIBANs},
		detector{"IP_ADDRESS", PackGlobal, findIPs},
		detector{"URL_WITH_TOKEN", PackGlobal, findTokenURLs},
	}
}

// isWord reports whether a value next to r is part of a longer word. An
// underscore is markdown or a field name, and text such as Chinese is written
// without spaces, so neither counts.
func isWord(r rune) bool { return unicode.IsDigit(r) || unicode.Is(unicode.Latin, r) }

// wordBefore and wordAfter report whether a match is glued to a longer word.
func wordBefore(text string, i int) bool {
	r, size := utf8.DecodeLastRuneInString(text[:i])
	return size > 0 && isWord(r)
}

func wordAfter(text string, i int) bool {
	r, size := utf8.DecodeRuneInString(text[i:])
	return size > 0 && isWord(r)
}

// scan offers the matches of pattern to accept, from left to right. accept
// returns where the value it took ends. A rejected match does not hide what is
// inside it: the search goes on at its next group. pattern must have a bounded
// length, or this would be quadratic.
func scan(text string, pattern *regexp.Regexp, accept func(start, end int) (int, bool)) {
	for pos := 0; pos < len(text); {
		m := pattern.FindStringIndex(text[pos:])
		if m == nil {
			return
		}
		start, end := pos+m[0], pos+m[1]
		if taken, ok := accept(start, end); ok {
			pos = taken
		} else {
			pos = nextGroup(text, start, end)
		}
	}
}

// nextGroup returns the first place after start, inside the match, where a run
// of letters or digits begins. Without one it returns end.
func nextGroup(text string, start, end int) int {
	alnum := func(b byte) bool { return b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' }
	for i := start + 1; i < end; i++ {
		if alnum(text[i]) && !alnum(text[i-1]) {
			return i
		}
	}
	return end
}

// digits returns the ASCII digits of s.
func digits(s string) string {
	out := make([]byte, 0, len(s))
	for i := range len(s) {
		if s[i] >= '0' && s[i] <= '9' {
			out = append(out, s[i])
		}
	}
	return string(out)
}

// longestValid returns the end of the longest leading part of text[start:end]
// that valid accepts, cutting one separated group at a time. It handles a
// pattern that also swallowed the number or word that follows a value.
func longestValid(text string, start, end int, valid func(string) bool) (int, bool) {
	for end > start {
		if !wordAfter(text, end) && valid(text[start:end]) {
			return end, true
		}
		cut := end - 1
		for cut > start && text[cut] != ' ' && text[cut] != '-' && text[cut] != '.' {
			cut--
		}
		end = cut
	}
	return 0, false
}
