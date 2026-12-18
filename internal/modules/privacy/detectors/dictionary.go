package detectors

import (
	"strings"
	"unicode"

	"github.com/egiwibowo13/weir/detectors/packs"
)

// Dictionaries returns the word list detectors. HEALTH_TERMS belongs to the
// global pack.
func Dictionaries() []Detector {
	health := newDictionary(packs.HealthTermsEN, packs.HealthTermsID)
	return []Detector{detector{"HEALTH_TERMS", PackGlobal, health.find}}
}

const scoreTerm = 0.5 // below every pattern, so a term never hides a value

// Endings that Indonesian joins to a noun, as in "diabetesnya".
var clitics = []string{"nya", "ku", "mu"}

// dictionary finds listed terms by looking up runs of words, which stays fast
// however long the list is.
type dictionary struct {
	terms    map[string]bool // lower case words joined by one space
	maxWords int
}

func newDictionary(lists ...string) dictionary {
	d := dictionary{terms: map[string]bool{}}
	for _, list := range lists {
		for line := range strings.Lines(list) {
			if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			d.add(line)
		}
	}
	return d
}

// add lists one term. A term without a letter or a digit is not listed.
func (d *dictionary) add(term string) bool {
	var words []string
	for _, w := range splitWords(term) {
		words = append(words, strings.ToLower(term[w.start:w.end]))
	}
	if len(words) == 0 {
		return false
	}
	d.terms[strings.Join(words, " ")] = true
	d.maxWords = max(d.maxWords, len(words))
	return true
}

// splitWords returns the runs of letters and digits. An apostrophe inside a
// word stays part of it.
func splitWords(text string) []match {
	var out []match
	start := -1
	for i, r := range text {
		inWord := unicode.IsLetter(r) || unicode.IsDigit(r) ||
			(r == '\'' && start >= 0 && i+1 < len(text) && unicode.IsLetter(rune(text[i+1])))
		switch {
		case inWord && start < 0:
			start = i
		case !inWord && start >= 0:
			out = append(out, match{start: start, end: i})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, match{start: start, end: len(text)})
	}
	return out
}

// joins reports whether two words can belong to one term: only spaces or a
// hyphen lie between them.
func joins(gap string) bool { return gap == "-" || (gap != "" && strings.TrimLeft(gap, " \t") == "") }

func (d dictionary) find(text string) []match {
	words := splitWords(text)
	var out []match
	for i := 0; i < len(words); i++ {
		var phrase strings.Builder
		best, bestEnd := -1, 0
		for n := 0; n < d.maxWords && i+n < len(words); n++ {
			w := words[i+n]
			if n > 0 {
				if !joins(text[words[i+n-1].end:w.start]) {
					break
				}
				phrase.WriteByte(' ')
			}
			phrase.WriteString(strings.ToLower(text[w.start:w.end]))
			if d.has(phrase.String()) {
				best, bestEnd = i+n, w.end
			}
		}
		if best >= 0 {
			out = append(out, match{words[i].start, bestEnd, scoreTerm})
			i = best
		}
	}
	return out
}

func (d dictionary) has(phrase string) bool {
	if d.terms[phrase] {
		return true
	}
	for _, ending := range clitics {
		if stem, ok := strings.CutSuffix(phrase, ending); ok && d.terms[stem] {
			return true
		}
	}
	return false
}
