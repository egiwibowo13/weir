package privacy

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// substitute returns what a character is scanned as: -1 to leave it out. Web
// pages and word processors write spaces and hyphens that look the same as the
// plain ones, and invisible characters can split a value apart.
func substitute(r rune) rune {
	switch {
	case r < utf8.RuneSelf:
		return r
	case unicode.Is(unicode.Zs, r):
		return ' '
	case r >= 0x2010 && r <= 0x2015 || r == 0x2212:
		return '-'
	case r == 0x00AD || r >= 0x200B && r <= 0x200D || r == 0x2060 || r == 0xFEFF:
		return -1
	}
	return r
}

// normalize returns the text to scan. When it differs from text, offsets gives
// for each of its bytes, and its end, the position in text.
func normalize(text string) (string, []int32) {
	if !strings.ContainsFunc(text, func(r rune) bool { return substitute(r) != r }) {
		return text, nil
	}
	var out strings.Builder
	var offsets []int32 // a request body is far under 2 GiB
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		switch to := substitute(r); {
		case to == r: // unchanged bytes, valid UTF 8 or not
			out.WriteString(text[i : i+size])
			for j := range size {
				offsets = append(offsets, int32(i+j))
			}
		case to >= 0:
			out.WriteRune(to)
			offsets = append(offsets, int32(i))
		}
		i += size
	}
	return out.String(), append(offsets, int32(len(text)))
}

// original moves spans of a normalized text to the text it came from.
func original(spans []Span, offsets []int32, length int) []Span {
	if offsets == nil {
		return spans
	}
	var out []Span
	for _, s := range spans {
		if s.Start >= 0 && s.End <= length && s.Start < s.End {
			s.Start, s.End = int(offsets[s.Start]), int(offsets[s.End])
			out = append(out, s)
		}
	}
	return out
}
