package detectors

import (
	"regexp"
	"strings"
)

// Separated groups hold at least three digits in the Indonesian forms, so that
// a following short number ("... 2 kali") is not taken in.
var phonePatterns = []*regexp.Regexp{
	// Indonesian mobile: 08xx, +62 8xx, 62 8xx.
	regexp.MustCompile(`(?:\+62|62|0)[ .\-]?8\d{1,2}(?:[ .\-]?\d{3,5}){2,3}`),
	// Indonesian landline, written with an area code.
	regexp.MustCompile(`(?:\(0[2-79]\d{1,2}\)[ \-]?|0[2-79]\d{1,2}-)\d{3,4}[ \-]?\d{3,4}`),
	// International, always with a plus sign.
	regexp.MustCompile(`\+[1-9]\d{0,2}(?:[ .\-]?\(\d{1,4}\))?(?:[ .\-]?\d{2,12}){1,5}`),
}

// NormalizePhone returns the E.164 form of a number. A leading 0 is read as
// Indonesian.
func NormalizePhone(number string) string {
	d := digits(number)
	switch {
	case strings.HasPrefix(strings.TrimLeft(number, " ("), "+"):
		return "+" + d
	case strings.HasPrefix(d, "0"):
		return "+62" + d[1:]
	default:
		return "+" + d
	}
}

// validPhone checks the number of digits of the E.164 form. Indonesian mobile
// numbers have 10 to 13 digits when written with a leading 0.
func validPhone(number string) bool {
	e164 := NormalizePhone(number)[1:]
	if strings.HasPrefix(e164, "628") {
		return len(e164) >= 11 && len(e164) <= 14
	}
	return len(e164) >= 8 && len(e164) <= 15
}

// gluedBefore reports whether a number continues a word or a longer code, such
// as INV-0812.
func gluedBefore(text string, start int) bool {
	if start > 0 && (text[start-1] == '-' || text[start-1] == '.') {
		return wordBefore(text, start-1)
	}
	return wordBefore(text, start)
}

func findPhones(text string) []match {
	var out []match
	for _, pattern := range phonePatterns {
		var found []match
		scan(text, pattern, func(start, end int) (int, bool) {
			if gluedBefore(text, start) {
				return 0, false
			}
			end, ok := longestValid(text, start, end, validPhone)
			if ok {
				found = append(found, match{start, end, scorePhone})
			}
			return end, ok
		})
		out = addApart(out, found) // an earlier pattern wins
	}
	return out
}
