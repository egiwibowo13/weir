package detectors

import (
	"regexp"
	"strings"
)

var (
	cardPattern = regexp.MustCompile(`\d(?:[ \-]?\d){12,18}`)
	ibanPattern = regexp.MustCompile(`[A-Z]{2}\d{2}(?: ?[A-Z0-9]){11,30}`)
)

func luhn(d string) bool {
	sum := 0
	for i := range len(d) {
		n := int(d[len(d)-1-i] - '0')
		if i%2 == 1 {
			if n *= 2; n > 9 {
				n -= 9
			}
		}
		sum += n
	}
	return sum%10 == 0
}

// validCard leaves out numbers that no card has: a leading 0, and the shorter
// 628 numbers, which are Indonesian phones that can pass Luhn by chance.
func validCard(s string) bool {
	d := digits(s)
	if len(d) < 13 || len(d) > 19 || d[0] == '0' || (strings.HasPrefix(d, "628") && len(d) <= 15) {
		return false
	}
	return luhn(d)
}

func findCards(text string) []match {
	var out []match
	for _, m := range cardPattern.FindAllStringIndex(text, -1) {
		if wordBefore(text, m[0]) || (m[0] > 0 && text[m[0]-1] == '+') {
			continue
		}
		if end, ok := longestValid(text, m[0], m[1], validCard); ok {
			out = append(out, match{m[0], end, scoreCard})
		}
	}
	return out
}

// validIBAN applies the mod 97 check of ISO 13616.
func validIBAN(s string) bool {
	s = strings.ReplaceAll(s, " ", "")
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	remainder := 0
	for _, c := range s[4:] + s[:4] {
		if c >= 'A' {
			remainder = (remainder*100 + int(c-'A') + 10) % 97
		} else {
			remainder = (remainder*10 + int(c-'0')) % 97
		}
	}
	return remainder == 1
}

func findIBANs(text string) []match {
	var out []match
	for _, m := range ibanPattern.FindAllStringIndex(text, -1) {
		if wordBefore(text, m[0]) {
			continue
		}
		if end, ok := longestValid(text, m[0], m[1], validIBAN); ok {
			out = append(out, match{m[0], end, scoreIBAN})
		}
	}
	return out
}
