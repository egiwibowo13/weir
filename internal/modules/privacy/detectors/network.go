package detectors

import (
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

var (
	ipv4Pattern = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}`)
	ipv6Pattern = regexp.MustCompile(`[0-9A-Fa-f]{0,4}(?::[0-9A-Fa-f]{0,4}){2,7}(?:(?:\.\d{1,3}){3})?`)
	urlPattern  = regexp.MustCompile("(?i)(?:https?|wss?|ftp)://[^\\s<>\"'`]+")
)

func findIPs(text string) []match {
	var out []match
	for _, m := range ipv6Pattern.FindAllStringIndex(text, -1) {
		start, end := m[0], m[1]
		// A single colon at either end is punctuation, two are a shortening.
		if strings.HasSuffix(text[start:end], ":") && !strings.HasSuffix(text[start:end], "::") {
			end--
		}
		if strings.HasPrefix(text[start:end], ":") && !strings.HasPrefix(text[start:end], "::") {
			start++
		}
		if wordBefore(text, start) || wordAfter(text, end) || text[start:end] == "::" {
			continue
		}
		if addr, err := netip.ParseAddr(text[start:end]); err == nil && addr.Is6() {
			out = append(out, match{start, end, scoreIP})
		}
	}
	var v4 []match
	for _, m := range ipv4Pattern.FindAllStringIndex(text, -1) {
		start, end := m[0], m[1]
		if wordBefore(text, start) || wordAfter(text, end) || dottedNumber(text, start, end) {
			continue
		}
		if _, err := netip.ParseAddr(text[start:end]); err == nil {
			v4 = append(v4, match{start, end, scoreIP})
		}
	}
	return addApart(out, v4) // the IPv4 part of an IPv6 address is not listed again
}

// dottedNumber reports whether the match is part of a longer dotted number,
// such as 1.2.3.4.5.
func dottedNumber(text string, start, end int) bool {
	digit := func(i int) bool { return i >= 0 && i < len(text) && text[i] >= '0' && text[i] <= '9' }
	return (start > 0 && text[start-1] == '.' && digit(start-2)) ||
		(end < len(text) && text[end] == '.' && digit(end+1))
}

// secretParam reports whether a query parameter name says its value is secret.
func secretParam(name string) bool {
	name = strings.ToLower(name)
	for _, suffix := range []string{"token", "secret", "signature", "apikey", "accesskey"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	for _, word := range []string{"key", "sig"} {
		if name == word || strings.HasSuffix(name, "_"+word) || strings.HasSuffix(name, "-"+word) {
			return true
		}
	}
	return false
}

// hasSecret looks at the parameters of the query and of the fragment, where
// OAuth puts access tokens. A URL that cannot be parsed is read as text.
func hasSecret(raw string) bool {
	_, params, _ := strings.Cut(raw, "?")
	if params == "" {
		_, params, _ = strings.Cut(raw, "#")
	}
	for _, pair := range strings.FieldsFunc(params, func(r rune) bool { return r == '&' || r == '#' || r == '?' }) {
		name, value, _ := strings.Cut(pair, "=")
		if decoded, err := url.QueryUnescape(name); err == nil {
			name = decoded
		}
		if value != "" && secretParam(name) {
			return true
		}
	}
	return false
}

func findTokenURLs(text string) []match {
	var out []match
	for _, m := range urlPattern.FindAllStringIndex(text, -1) {
		raw := strings.TrimRight(text[m[0]:m[1]], ".,;:!?)]}")
		if hasSecret(raw) {
			out = append(out, match{m[0], m[0] + len(raw), scoreURL})
		}
	}
	return out
}
