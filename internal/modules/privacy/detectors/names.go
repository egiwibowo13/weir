package detectors

import (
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
	maxName   = 4 // words
)

var (
	commonWords = wordSet(packs.CommonWords)
	knownNames  = wordSet(packs.NamesID)

	// labels are followed by a name, however it is written.
	labels = phrases(
		"atas nama", "a n", "nama", "nama saya", "nama lengkap", "nama pasien", "nama nasabah", "nama pemohon",
		"penerima manfaat", "pemegang polis",
	)
	// titles are followed by a name that starts with a capital or is known.
	titles = phrases(
		"pak", "bapak", "bu", "ibu", "sdr", "sdri", "saudara", "saudari", "tn", "tuan", "ny", "nyonya", "mr", "mrs",
		"ms", "nasabah", "pasien", "dear", "kak", "mas", "mbak",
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
		!commonWords[strings.ToLower(word)]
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
		case cued(text, words, i, labels):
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

// startsSentence reports whether only space or a sentence end is before at.
func startsSentence(text string, at int) bool {
	before := strings.TrimRight(text[:at], " \t\r")
	return before == "" || strings.ContainsRune(".!?\n", rune(before[len(before)-1]))
}

// trimEntity cuts common words off the edges of what the NER service found at
// text[from:to], and drops it when nothing that could be a name is left. The
// model takes labels, acronyms, amounts and first words of sentences for names.
func trimEntity(kind, text string, from, to int) (start, end int, ok bool) {
	value := text[from:to]
	if strings.ContainsRune(value, '_') {
		return 0, 0, false
	}
	words := wordsOf(value)
	for len(words) > 0 && commonWords[words[0].lower()] {
		words = words[1:]
	}
	for len(words) > 0 && commonWords[words[len(words)-1].lower()] {
		words = words[:len(words)-1]
	}
	if len(words) == 0 {
		return 0, 0, false
	}
	// Numbers belong in an address, next to the name of a place.
	digit := func(w word) bool { return strings.ContainsFunc(w.text, unicode.IsDigit) }
	named := func(w word) bool { return len(w.text) >= 3 && nameShaped(w.text) }
	if slices.ContainsFunc(words, digit) && (kind != "ADDRESS" || !slices.ContainsFunc(words, named)) {
		return 0, 0, false
	}
	start, end = words[0].start, words[len(words)-1].end
	// A single unknown word has its capital from the sentence, not from being a
	// name.
	if len(words) == 1 && !knownNames[words[0].lower()] && startsSentence(text, from+start) {
		return 0, 0, false
	}
	rest := value[start:end]
	acronym := len(words) == 1 && len(rest) <= 5 && strings.ToUpper(rest) == rest && strings.ToLower(rest) != rest
	if acronym || !strings.ContainsFunc(rest, unicode.IsLetter) {
		return 0, 0, false
	}
	return start, end, true
}
