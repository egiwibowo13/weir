package detectors

import (
	"regexp"
	"slices"
)

// nextIBAN finds the next text shaped like an IBAN from pos on: two capital
// letters, two digits, then 11 to 30 capitals or digits, each with at most one
// space before it. It matches what the pattern
// [A-Z]{2}\d{2}(?: ?[A-Z0-9]){11,30} matches, without the cost of a regexp on
// a large text full of near misses.
func nextIBAN(text string, pos int) (start, end int, ok bool) {
	upper := func(b byte) bool { return b >= 'A' && b <= 'Z' }
	digit := func(b byte) bool { return b >= '0' && b <= '9' }
	for start = pos; start+4 <= len(text); start++ {
		if !upper(text[start]) || !upper(text[start+1]) || !digit(text[start+2]) || !digit(text[start+3]) {
			continue
		}
		end = start + 4
		count := 0
		for count < 30 {
			i := end
			if i < len(text) && text[i] == ' ' {
				i++
			}
			if i >= len(text) || !upper(text[i]) && !digit(text[i]) {
				break
			}
			end = i + 1
			count++
		}
		if count >= 11 {
			return start, end, true
		}
	}
	return 0, 0, false
}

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
// 628 numbers, which are Indonesian phones that can pass Luhn by chance. Order
// numbers and timestamps pass Luhn one time in ten, so a number must also start
// and be long like the cards of a known issuer, unless the text speaks of a
// card.
func validCard(d []byte, spoken func() bool) bool {
	if d[0] == '0' || (len(d) <= 15 && d[0] == '6' && d[1] == '2' && d[2] == '8') {
		return false
	}
	return luhn(d) && (issued(d) || spoken())
}

// issued reports whether the number has the first digits and the length of the
// cards of an issuer.
func issued(d []byte) bool {
	length := len(d)
	lead := func(n int) int {
		out := 0
		for _, c := range d[:n] {
			out = out*10 + int(c-'0')
		}
		return out
	}
	one, two, three, four := lead(1), lead(2), lead(3), lead(4)
	switch {
	case four >= 2200 && four <= 2204: // Mir
		return length >= 16
	case one == 4: // Visa
		return length == 13 || length == 16 || length == 19
	case two >= 51 && two <= 55 || four >= 2221 && four <= 2720: // Mastercard
		return length == 16
	case two == 34 || two == 37: // American Express
		return length == 15
	case three >= 300 && three <= 305 || two == 36 || two == 38 || two == 39: // Diners Club
		return length == 14
	case four >= 3528 && four <= 3589: // JCB
		return length >= 16
	case four == 6011 || two == 65 || three >= 644 && three <= 649: // Discover
		return length >= 16
	case two == 62: // UnionPay
		return length >= 16
	case two == 50 || two >= 56 && two <= 69: // Maestro
		return length >= 13
	}
	return false
}

// cardWords also matches field names, such as card_number and paymentCard.
var cardWords = regexp.MustCompile(`(?:(?i:(?:^|[^a-z0-9])(?:kartu|card|cc|debit|kredit|credit|visa|mastercard|amex|jcb))|[a-z](?:Card|Kartu))`)

// cardMentions says whether a card is mentioned shortly before or after a
// number. The words are found once, and only when a number needs them.
type cardMentions struct {
	text         string
	starts, ends []int
	found        bool
}

func (c *cardMentions) near(start, end int) bool {
	if !c.found {
		for _, m := range cardWords.FindAllStringIndex(c.text, -1) {
			c.starts, c.ends = append(c.starts, m[0]), append(c.ends, m[1])
		}
		c.found = true
	}
	before, _ := slices.BinarySearch(c.ends, start+1)
	after, _ := slices.BinarySearch(c.starts, end)
	return before > 0 && start-c.ends[before-1] <= contextWindow ||
		after < len(c.starts) && c.starts[after]-end <= contextWindow
}

// findCards reads digits joined by single spaces or hyphens. It tries every
// group as a start, also inside a number already found, as the first window that
// passes Luhn may begin before the real card and end inside it. Overlapping
// windows are joined. It is written by hand as a pattern tried at every group is
// far too slow on long rows of digits.
func findCards(text string) []match {
	digit := func(i int) bool { return i < len(text) && text[i] >= '0' && text[i] <= '9' }
	var out []match
	spoken := cardMentions{text: text}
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
			if end := ends[n]; end > 0 && !wordAfter(text, end) && validCard(number[:n], func() bool { return spoken.near(start, end) }) {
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
	// Without spaces, in a buffer: this runs for every candidate of a large text.
	var buf [34]byte
	n := 0
	for i := range len(s) {
		if s[i] == ' ' {
			continue
		}
		if n == len(buf) {
			return false
		}
		buf[n] = s[i]
		n++
	}
	if n < 15 {
		return false
	}
	remainder := 0
	for i := range n {
		// The first four characters are read last.
		if c := buf[(i+4)%n]; c >= 'A' {
			remainder = (remainder*100 + int(c-'A') + 10) % 97
		} else {
			remainder = (remainder*10 + int(c-'0')) % 97
		}
	}
	return remainder == 1
}

func findIBANs(text string) []match {
	var out []match
	for pos := 0; ; {
		start, end, ok := nextIBAN(text, pos)
		if !ok {
			return out
		}
		if !wordBefore(text, start) {
			if taken, ok := longestValid(text, start, end, validIBAN); ok {
				out = append(out, match{start, taken, scoreIBAN})
				pos = taken
				continue
			}
		}
		pos = nextGroup(text, start, end)
	}
}
