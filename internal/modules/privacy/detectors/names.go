package detectors

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/weirhq/weir/detectors/packs"
)

// Names are read from what surrounds them and from a list of common ones. The
// NER service adds to this, and is weak on Indonesian text.

const (
	// Above the NER service, below every number and the address pattern.
	scoreName = 0.65
	maxName   = 6 // words
)

var (
	commonWords = wordSet(packs.CommonWords)
	knownNames  = wordSet(packs.NamesID)

	// labels are followed by a name, however it is written.
	labels = phrases(
		"atas nama", "a n", "nama saya", "nama lengkap", "nama pasien", "nama nasabah", "nama pemohon",
		"penerima manfaat", "pemegang polis",
	)
	fieldLabels = wordSet("nama name")
	// titles are followed by a name that starts with a capital or is known.
	titles = phrases(
		"pak", "bapak", "bu", "ibu", "sdr", "sdri", "saudara", "saudari", "tn", "tuan", "ny", "nyonya", "mr", "mrs",
		"ms", "nasabah", "pasien", "dear", "kak", "mas", "mbak", "nama",
	)
)

// cue is a set of phrases that come before a name. last holds their last words,
// so that most places are passed over at once.
type cue struct{ all, last map[string]bool }

func phrases(list ...string) cue {
	c := cue{map[string]bool{}, map[string]bool{}}
	for _, phrase := range list {
		words := strings.Fields(phrase)
		c.all[phrase], c.last[words[len(words)-1]] = true, true
	}
	return c
}

func wordSet(list string) map[string]bool {
	out := map[string]bool{}
	for line := range strings.Lines(list) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		for _, word := range strings.Fields(line) {
			out[word] = true
		}
	}
	return out
}

func capitalized(word string) bool {
	r, _ := utf8.DecodeRuneInString(word)
	return unicode.IsUpper(r)
}

// nameShaped reports whether a word can be part of a name.
func nameShaped(word string) bool {
	return len(word) >= 2 && !strings.ContainsFunc(word, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }) &&
		!isCommon(strings.ToLower(word))
}

// word is one run of letters and digits. Its text is lowered only when asked,
// as a large request holds very many words.
type word struct {
	match
	text string
}

func (w word) lower() string { return strings.ToLower(w.text) }

func wordsOf(text string) []word {
	found := splitWords(text)
	out := make([]word, len(found))
	for i, w := range found {
		out[i] = word{w, text[w.start:w.end]}
	}
	return out
}

// hasWord reports whether two letters stand next to each other anywhere, which
// every name needs.
func hasWord(text string) bool {
	before := false
	for _, r := range text {
		letter := unicode.IsLetter(r)
		if letter && before {
			return true
		}
		before = letter
	}
	return false
}

// spaced reports whether only spaces lie between two words.
func spaced(text string, a, b word) bool {
	gap := text[a.end:b.start]
	return gap != "" && strings.TrimLeft(gap, " \t") == ""
}

// cued reports whether one of the phrases ends right before word i, followed by
// nothing but spaces, a dot or a colon.
func cued(text string, words []word, i int, c cue) bool {
	if i == 0 || !c.last[words[i-1].lower()] || strings.Trim(text[words[i-1].end:words[i].start], " \t.:") != "" {
		return false
	}
	before := ""
	for n := 1; n <= 3 && i-n >= 0; n++ {
		before = strings.TrimSuffix(words[i-n].lower()+" "+before, " ")
		if c.all[before] {
			return true
		}
	}
	return false
}

// colonLabel reports whether word i follows a form label such as "nama:". A
// colon marks a field, so what follows is taken whatever its case.
func colonLabel(text string, words []word, i int) bool {
	if i == 0 || !fieldLabels[words[i-1].lower()] {
		return false
	}
	gap := text[words[i-1].end:words[i].start]
	return strings.Contains(gap, ":") && strings.Trim(gap, " \t:") == ""
}

// Endings and beginnings that Indonesian joins to a base word, as in
// "dibayarkan" from "bayar". They only count with a listed base of four or more
// letters, so that a name such as Dimas is not read as "di" and "mas".
var (
	prefixes = []string{"meng", "meny", "mem", "men", "me", "ber", "ter", "di", "peng", "peny", "pem", "pen", "pe", "per", "se", "ke"}
	suffixes = []string{"kan", "nya", "lah", "kah", "an", "i"}
)

// isCommon reports whether a lower case word is an everyday word, or one built
// from one.
func isCommon(word string) bool {
	if commonWords[word] {
		return true
	}
	if len(word) < 7 {
		return false
	}
	for _, p := range append([]string{""}, prefixes...) {
		rest, ok := strings.CutPrefix(word, p)
		if !ok {
			continue
		}
		for _, s := range append([]string{""}, suffixes...) {
			if p == "" && s == "" {
				continue
			}
			if base, ok := strings.CutSuffix(rest, s); ok && len(base) >= 4 && commonWords[base] {
				return true
			}
		}
	}
	return false
}

func findPeople(text string) []match {
	if !hasWord(text) {
		return nil
	}
	words := wordsOf(text)
	// Whether each word can be part of a name, judged once.
	shaped := make([]bool, len(words))
	for i, w := range words {
		shaped[i] = nameShaped(w.text)
	}
	// run counts the words from i on that are one name.
	run := func(i int, ok func(word) bool) int {
		n := 0
		for i+n < len(words) && n < maxName && shaped[i+n] && ok(words[i+n]) && (n == 0 || spaced(text, words[i+n-1], words[i+n])) {
			n++
		}
		return n
	}
	var out []match
	for i := 0; i < len(words); i++ {
		if !shaped[i] {
			continue
		}
		n := 0
		switch {
		case cued(text, words, i, labels), colonLabel(text, words, i):
			n = run(i, func(word) bool { return true })
		case cued(text, words, i, titles):
			n = run(i, func(w word) bool { return capitalized(w.text) || knownNames[w.lower()] })
		}
		if n == 0 {
			// Two or more words together, at least one of them a common name.
			// In lower case, two of them must be.
			upper := run(i, func(w word) bool { return capitalized(w.text) })
			if upper >= 2 && slices.ContainsFunc(words[i:i+upper], func(w word) bool { return knownNames[w.lower()] }) {
				n = upper
			} else if knownNames[words[i].lower()] {
				if n = run(i, func(w word) bool { return knownNames[w.lower()] }); n < 2 {
					n = 0
				}
			}
		}
		if n > 0 {
			out = append(out, match{words[i].start, words[i+n-1].end, scoreName})
			i += n - 1
		}
	}
	return out
}

// placeWords are everyday words that are also part of the names of places, such
// as Kebayoran Baru. areaWords label a place, so a name after one is its name.
var (
	placeWords = wordSet("baru lama barat timur selatan utara tengah pusat atas bawah besar")
	areaWords  = wordSet("kel kelurahan desa kec kecamatan kota kab kabupaten provinsi prov")
)

var cityName = regexp.MustCompile(`^` + city + `$`)

// NameAfterAddress reports whether a name found inside an address is a person
// written after it: it follows a comma, with at most titles and everyday words
// such as "penerima" between, and is no city or area. before is the part of the
// address in front of the name.
func NameAfterAddress(before, name string) bool {
	comma := strings.LastIndexByte(before, ',')
	if comma < 0 || cityName.MatchString(name) {
		return false
	}
	for _, w := range wordsOf(before[comma+1:]) {
		if lower := w.lower(); areaWords[lower] || !titles.all[lower] && !isCommon(lower) {
			return false
		}
	}
	return true
}

// streetWords start an address, so they stay part of one.
var streetWords = map[string]bool{"jalan": true, "jln": true, "jl": true, "gang": true, "gg": true}

// trimEntity cuts common words and numbers off the edges of what the NER
// service found, and drops it only when nothing is left. The model takes
// labels, acronyms and amounts for names, but a name lost is worse than a word
// too many, so anything that could be one stays.
func trimEntity(kind, value string) (start, end int, ok bool) {
	words := wordsOf(value)
	filler := func(w word) bool {
		lower := w.lower()
		if knownNames[lower] || kind == "ADDRESS" && (streetWords[lower] || placeWords[lower]) {
			return false
		}
		// Numbers belong in an address, next to the name of a place.
		return isCommon(lower) || kind != "ADDRESS" && strings.ContainsFunc(w.text, unicode.IsDigit)
	}
	for len(words) > 0 && filler(words[0]) {
		words = words[1:]
	}
	for len(words) > 0 && filler(words[len(words)-1]) {
		words = words[:len(words)-1]
	}
	// Numbers alone, such as an amount, name no place.
	// A lone letter, as in a queue number "G-601", is no name. A place needs three.
	need := 2
	if kind == "ADDRESS" {
		need = 3
	}
	named := func(w word) bool {
		return !strings.ContainsFunc(w.text, unicode.IsDigit) && utf8.RuneCountInString(w.text) >= need
	}
	if !slices.ContainsFunc(words, named) {
		return 0, 0, false
	}
	start, end = words[0].start, words[len(words)-1].end
	// The model takes a city for a name. The patterns already hold the cities.
	if kind == "PERSON" && cityName.MatchString(value[start:end]) {
		return 0, 0, false
	}
	return start, end, true
}
