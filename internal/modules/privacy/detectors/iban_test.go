package detectors

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
)

// nextIBAN must find what its pattern finds.
func TestNextIBANMatchesPattern(t *testing.T) {
	pattern := regexp.MustCompile(`[A-Z]{2}\d{2}(?: ?[A-Z0-9]){11,30}`)
	pieces := []string{"A", "B", "Z", "0", "1", "9", " ", " ", "  ", "a", "-", "é", "DE89", "3704 0044 0532 0130 00"}
	r := rand.New(rand.NewPCG(1, 2))
	for range 200000 {
		var b strings.Builder
		for range r.IntN(60) {
			b.WriteString(pieces[r.IntN(len(pieces))])
		}
		text := b.String()
		pos := 0
		if len(text) > 0 {
			pos = r.IntN(len(text))
		}
		start, end, ok := nextIBAN(text, pos)
		want := pattern.FindStringIndex(text[pos:])
		if ok != (want != nil) || ok && (start != pos+want[0] || end != pos+want[1]) {
			t.Fatalf("%q from %d: %d %d %v, pattern %v", text, pos, start, end, ok, want)
		}
	}
}
