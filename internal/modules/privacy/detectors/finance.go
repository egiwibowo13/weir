package detectors

import (
	"regexp"
	"strings"
)

var ibanPattern = regexp.MustCompile(`[A-Z]{2}\d{2}(?: ?[A-Z0-9]){11,30}`)

// A card number has 13 to 19 digits.
const minCard, maxCard = 13, 19

func luhn(d []byte) bool {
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
func validCard(d []byte) bool {
	if d[0] == '0' || (len(d) <= 15 && d[0] == '6' && d[1] == '2' && d[2] == '8') {
		return false
	}
	return luhn(d)
}

// findCards reads digits joined by single spaces or hyphens. It tries every
// group as a start, also inside a number already found, as the first window that
// passes Luhn may begin before the real card and end inside it. Overlapping
// windows are joined. It is written by hand as a pattern tried at every group is
// far too slow on long rows of digits.
func findCards(text string) []match {
	digit := func(i int) bool { return i < len(text) && text[i] >= '0' && text[i] <= '9' }
	var out []match
	var number [maxCard]byte
	var ends [maxCard + 1]int // where a group of the number ends, by digit count
	for start := 0; start < len(text); start++ {
		if !digit(start) || (start > 0 && (digit(start-1) || text[start-1] == '+')) || wordBefore(text, start) {
			continue
		}
		clear(ends[:])
		count := 0
		for i := start; count < maxCard; {
			number[count] = text[i]
			count++
			i++
			if digit(i) {
				continue
			}
			ends[count] = i
			if i >= len(text) || (text[i] != ' ' && text[i] != '-') || !digit(i+1) {
				break
			}
			i++
		}
		for n := count; n >= minCard; n-- {
			if end := ends[n]; end > 0 && !wordAfter(text, end) && validCard(number[:n]) {
				if last := len(out) - 1; last >= 0 && start < out[last].end {
					out[last].end = max(out[last].end, end)
				} else {
					out = append(out, match{start, end, scoreCard})
				}
				break
			}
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
	scan(text, ibanPattern, func(start, end int) (int, bool) {
		if wordBefore(text, start) {
			return 0, false
		}
		end, ok := longestValid(text, start, end, validIBAN)
		if ok {
			out = append(out, match{start, end, scoreIBAN})
		}
		return end, ok
	})
	return out
}
