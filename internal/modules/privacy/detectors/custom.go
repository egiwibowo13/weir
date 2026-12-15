package detectors

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// PackCustom is the pack of the detectors an admin adds.
const PackCustom = "custom"

// Limits of a custom detector.
const (
	MaxPatternLength = 500
	MaxWords         = 1000
	MaxWordLength    = 100
)

// scoreCustom puts a custom value above the word lists and below the values
// that have a checksum.
const scoreCustom = 0.7

// Errors returned for a custom detector that cannot be built. They never quote
// the pattern or the words.
var (
	ErrPatternEmpty    = errors.New("detectors: the pattern is empty")
	ErrPatternTooLong  = fmt.Errorf("detectors: the pattern is longer than %d characters", MaxPatternLength)
	ErrPatternInvalid  = errors.New("detectors: the pattern is not valid RE2 syntax")
	ErrPatternMatchesE = errors.New("detectors: the pattern matches empty text")
	ErrWordsEmpty      = errors.New("detectors: the word list is empty")
	ErrWordsTooMany    = fmt.Errorf("detectors: more than %d words", MaxWords)
	ErrWordInvalid     = fmt.Errorf("detectors: a word is empty, has no letter or digit, or is longer than %d characters", MaxWordLength)
)

// CompilePattern checks and compiles a custom pattern. Go regexp is RE2, so a
// pattern cannot make a scan slow in a way that grows faster than its input.
func CompilePattern(pattern string) (*regexp.Regexp, error) {
	switch {
	case strings.TrimSpace(pattern) == "":
		return nil, ErrPatternEmpty
	case utf8.RuneCountInString(pattern) > MaxPatternLength:
		return nil, ErrPatternTooLong
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, ErrPatternInvalid // the parser error quotes the pattern
	}
	if re.MatchString("") {
		return nil, ErrPatternMatchesE
	}
	return re, nil
}

// NewPattern returns a detector that finds what pattern matches.
func NewPattern(id, pattern string) (Detector, error) {
	re, err := CompilePattern(pattern)
	if err != nil {
		return nil, err
	}
	return detector{id, PackCustom, func(text string) []match {
		var out []match
		for _, m := range re.FindAllStringIndex(text, -1) {
			if m[1] > m[0] {
				out = append(out, match{m[0], m[1], scoreCustom})
			}
		}
		return out
	}}, nil
}

// NewWords returns a detector that finds the listed words and phrases, in any
// letter case.
func NewWords(id string, words []string) (Detector, error) {
	d, err := wordList(words)
	if err != nil {
		return nil, err
	}
	return detector{id, PackCustom, func(text string) []match {
		found := d.find(text)
		for i := range found {
			found[i].score = scoreCustom
		}
		return found
	}}, nil
}

func wordList(words []string) (dictionary, error) {
	switch {
	case len(words) == 0:
		return dictionary{}, ErrWordsEmpty
	case len(words) > MaxWords:
		return dictionary{}, ErrWordsTooMany
	}
	d := dictionary{terms: map[string]bool{}}
	for _, w := range words {
		if utf8.RuneCountInString(w) > MaxWordLength {
			return dictionary{}, ErrWordInvalid
		}
		if !d.add(w) {
			return dictionary{}, ErrWordInvalid
		}
	}
	return d, nil
}
