package privacy

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Web pages and word processors write spaces and hyphens that look the same as
// the plain ones, and invisible characters can split a value apart. An
// invisible character can also be all that separates a label from its value, so
// a text holding one is scanned both with and without it.

func substitute(r rune) rune {
	switch {
	case r >= utf8.RuneSelf && unicode.Is(unicode.Zs, r):
		return ' '
	case r >= 0x2010 && r <= 0x2015 || r == 0x2212:
		return '-'
	}
	return r
}

func invisible(r rune) bool {
	return r == 0x00AD || r >= 0x200B && r <= 0x200D || r == 0x2060 || r == 0xFEFF
}

// view is a copy of a text as the detectors read it.
type view struct {
	text string
	// offsets gives, for each byte of text and its end, the position in the
	// original. It is nil when both are the same.
	offsets []int32 // a request body is far under 2 GiB
}

// views returns the copies to scan: one with look alikes replaced, and a second
// without invisible characters when there are any.
func views(text string) []view {
	out := []view{rewrite(text, false)}
	if strings.ContainsFunc(text, invisible) {
		out = append(out, rewrite(text, true))
	}
	return out
}

func rewrite(text string, strip bool) view {
	changes := func(r rune) bool { return substitute(r) != r || (strip && invisible(r)) }
	if !strings.ContainsFunc(text, changes) {
		return view{text: text}
	}
	var out strings.Builder
	var offsets []int32
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		switch to := substitute(r); {
		case strip && invisible(r):
		case to == r: // unchanged bytes, valid UTF 8 or not
			out.WriteString(text[i : i+size])
			for j := range size {
				offsets = append(offsets, int32(i+j))
			}
		default:
			out.WriteRune(to)
			offsets = append(offsets, int32(i))
		}
		i += size
	}
	return view{out.String(), append(offsets, int32(len(text)))}
}

// original moves spans of a view to the text it came from.
func (v view) original(spans []Span) []Span {
	if v.offsets == nil {
		return spans
	}
	var out []Span
	for _, s := range spans {
		if s.Start >= 0 && s.End <= len(v.text) && s.Start < s.End {
			s.Start, s.End = int(v.offsets[s.Start]), int(v.offsets[s.End])
			out = append(out, s)
		}
	}
	return out
}
