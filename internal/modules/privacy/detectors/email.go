package detectors

import (
	"regexp"
	"strings"
)

var emailPattern = regexp.MustCompile(`[\p{Latin}0-9._%+'\-]+@(?:[\p{Latin}0-9](?:[\p{Latin}0-9\-]{0,61}[\p{Latin}0-9])?\.)+[\p{Latin}]{2,63}`)

func findEmails(text string) []match {
	var out []match
	for _, m := range emailPattern.FindAllStringIndex(text, -1) {
		start, end := m[0], m[1]
		// Quotes and punctuation around an address are not part of it.
		start += len(text[start:end]) - len(strings.TrimLeft(text[start:end], ".'-"))
		at := strings.IndexByte(text[start:end], '@')
		if at <= 0 || wordAfter(text, end) {
			continue
		}
		local := text[start : start+at]
		if strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
			continue
		}
		out = append(out, match{start, end, scoreEmail})
	}
	return out
}
