package detectors

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// PackSecrets is the detector pack for credentials.
const PackSecrets = "secrets"

// A connection string outranks the email address its password and host can
// look like. A URL with a token still outranks all of these, so that the whole
// URL is covered; the scan result lists the secret inside it.
const (
	scoreDB     = 0.995
	scoreSecret = 0.99
)

// Secrets returns the detectors of the secrets pack.
func Secrets() []Detector {
	return []Detector{
		detector{"SECRET_API_KEY", PackSecrets, findAPIKeys},
		detector{"PRIVATE_KEY", PackSecrets, findPrivateKeys},
		detector{"JWT", PackSecrets, findJWTs},
		detector{"DB_CONNECTION", PackSecrets, findConnections},
	}
}

type keyFormat struct {
	literals []string // one of them is in every key of the format
	pattern  *regexp.Regexp
}

// providerKey matches a key that does not continue a word. The boundary is part
// of the pattern, so that "risk-" cannot take the "sk-" of a key after it. That
// makes the pattern slow to search for, hence the literals.
func providerKey(format string, literals ...string) keyFormat {
	return keyFormat{literals, regexp.MustCompile(`(?:^|[^A-Za-z0-9])(` + format + `)`)}
}

// providerKeys are the key formats of well known services.
var providerKeys = []keyFormat{
	providerKey(`(?:AKIA|ASIA)[0-9A-Z]{16}`, "AKIA", "ASIA"),                       // AWS
	providerKey(`gh[pousr]_[A-Za-z0-9]{36,255}`, "gh"),                             // GitHub
	providerKey(`github_pat_[A-Za-z0-9_]{22,255}`, "github_pat_"),                  // GitHub
	providerKey(`sk-[A-Za-z0-9_\-]{20,}`, "sk-"),                                   // OpenAI and Anthropic
	providerKey(`xox[abposr]-[A-Za-z0-9\-]{10,}`, "xox"),                           // Slack
	providerKey(`xapp-\d-[A-Z0-9]+-\d+-[a-f0-9]+`, "xapp-"),                        // Slack
	providerKey(`hooks\.slack\.com/services/[A-Za-z0-9/]{20,}`, "hooks.slack.com"), // Slack webhook
	providerKey(`(?:sk|rk)_(?:live|test)_[A-Za-z0-9]{16,}`, "sk_", "rk_"),          // Stripe
	providerKey(`whsec_[A-Za-z0-9]{24,}`, "whsec_"),                                // Stripe
	providerKey(`AIza[0-9A-Za-z_\-]{35}`, "AIza"),                                  // Google
	providerKey(`ya29\.[0-9A-Za-z_\-]{30,}`, "ya29."),                              // Google
	providerKey(`GOCSPX-[A-Za-z0-9_\-]{28}`, "GOCSPX-"),                            // Google
	providerKey(`wr_(?:live|test)_[A-Za-z0-9]{32}`, "wr_"),                         // Weir
}

// assigned finds a name that says its value is secret, up to where the value
// starts. Group 1 is the separator. Quotes may be escaped, as in JSON that is
// itself inside a string.
var assigned = regexp.MustCompile(`(?i)(?:api[_\-]?key|secret[_\-]?(?:access[_\-]?)?key|client[_\-]?secret|secret|token|password|passwd|pwd|bearer|authorization|kata[ _]sandi)` +
	`(?:\\?["'])?(\s*(?::=|=>|[:=])\s*|\s+(?:is|adalah)\s+|\s+)`)

// basicAuth is the value of an HTTP basic authorization header.
var basicAuth = regexp.MustCompile(`(?i)basic\s+([A-Za-z0-9+/]{8,512}={0,2})`)

// queryNext is the start of the next parameter of a query string.
var queryNext = regexp.MustCompile(`&[A-Za-z0-9_\-]{1,40}=`)

const maxValue = 512 // bytes of a generic secret that are looked at

// valueAt returns the value that starts at i: the content of a quoted string, or
// else everything up to a space.
func valueAt(text string, i int) (start, end int) {
	window := text[i:min(len(text), i+maxValue)]
	escaped := strings.HasPrefix(window, `\`) && len(window) > 1 && strings.IndexByte("\"'", window[1]) >= 0
	if escaped {
		window, i = window[1:], i+1
	}
	if window != "" && strings.IndexByte("\"'`", window[0]) >= 0 {
		quote := window[:1]
		if escaped {
			quote = `\` + quote
		}
		body := window[1:]
		if n := strings.Index(body, quote); n >= 0 {
			body = body[:n]
		}
		if n := strings.IndexByte(body, '\n'); n >= 0 {
			body = body[:n]
		}
		return i + 1, i + 1 + len(body)
	}
	if n := strings.IndexFunc(window, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("\"'`", r) }); n >= 0 {
		window = window[:n]
	}
	if next := queryNext.FindStringIndex(window); next != nil {
		window = window[:next[0]]
	}
	// Punctuation that ends a sentence or closes a bracket opened before the
	// value is not part of it. "!" stays, as passwords end in it.
	for window != "" {
		last := window[len(window)-1]
		open := map[byte]string{')': "(", ']': "[", '}': "{"}[last]
		if strings.IndexByte(".,;\\", last) < 0 && (open == "" || strings.Contains(window, open)) {
			break
		}
		window = window[:len(window)-1]
	}
	return i, i + len(window)
}

// secretNames holds a part of every name of assigned.
var secretNames = []string{"key", "secret", "token", "passw", "pwd", "bearer", "authorization", "sandi"}

// entropy is the Shannon entropy of s in bits per byte.
func entropy(s string) float64 {
	var count [256]int
	for i := range len(s) {
		count[s[i]]++
	}
	out := 0.0
	for _, n := range count {
		if n > 0 {
			p := float64(n) / float64(len(s))
			out -= p * math.Log2(p)
		}
	}
	return out
}

// looksRandom tells a secret from a word, a number or a placeholder.
func looksRandom(value string) bool {
	if strings.HasPrefix(value, "$") || strings.HasPrefix(value, "<") || strings.Contains(value, "://") || strings.Contains(strings.ToLower(value), "xxxx") {
		return false
	}
	return strings.ContainsFunc(value, unicode.IsLetter) && strings.ContainsFunc(value, unicode.IsDigit) &&
		entropy(value) >= 2.75
}

// tokensApart returns the matches of pattern that are not glued to a longer
// word and pass keep.
func tokensApart(text string, pattern *regexp.Regexp, keep func(string) bool) []match {
	var out []match
	for _, m := range pattern.FindAllStringIndex(text, -1) {
		if !wordBefore(text, m[0]) && !wordAfter(text, m[1]) && keep(text[m[0]:m[1]]) {
			out = append(out, match{m[0], m[1], scoreSecret})
		}
	}
	return out
}

func findAPIKeys(text string) []match {
	var out []match
	for _, key := range providerKeys {
		if !slices.ContainsFunc(key.literals, func(l string) bool { return strings.Contains(text, l) }) {
			continue
		}
		var found []match
		for _, m := range key.pattern.FindAllStringSubmatchIndex(text, -1) {
			// A digit tells a key from a long hyphenated name.
			if !wordAfter(text, m[3]) && strings.ContainsFunc(text[m[2]:m[3]], unicode.IsDigit) {
				found = append(found, match{m[2], m[3], scoreSecret})
			}
		}
		out = addApart(out, found)
	}
	out = addApart(out, findBasicAuth(text))
	return addApart(out, findAssigned(text))
}

func findBasicAuth(text string) []match {
	var out []match
	if !mentions(text, "basic") {
		return nil
	}
	for _, m := range basicAuth.FindAllStringSubmatchIndex(text, -1) {
		data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(text[m[2]:m[3]], "="))
		if err == nil && bytes.IndexByte(data, ':') >= 0 {
			out = append(out, match{m[2], m[3], scoreSecret})
		}
	}
	return out
}

func findAssigned(text string) []match {
	if !mentions(text, secretNames...) {
		return nil
	}
	var out []match
	covered := 0
	for _, m := range assigned.FindAllStringSubmatchIndex(text, -1) {
		start, end := valueAt(text, m[1])
		// After a bare space only a long value counts, as in "Bearer <token>".
		spaceOnly := strings.TrimSpace(text[m[2]:m[3]]) == ""
		if start < covered || (spaceOnly && end-start < 16) || end-start < 8 || !looksRandom(text[start:end]) {
			continue
		}
		covered = end
		out = append(out, match{start, end, scoreSecret})
	}
	return out
}

var (
	pemBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]{0,30}PRIVATE KEY(?: BLOCK)?-----`)
	pemEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]{0,30}PRIVATE KEY(?: BLOCK)?-----`)
)

// findPrivateKeys covers a PEM block. Without its end line everything after the
// header is covered, as a cut key is still a key.
func findPrivateKeys(text string) []match {
	var out []match
	covered := 0
	for _, m := range pemBegin.FindAllStringIndex(text, -1) {
		if m[0] < covered {
			continue
		}
		covered = len(text)
		if end := pemEnd.FindStringIndex(text[m[1]:]); end != nil {
			covered = m[1] + end[1]
		}
		out = append(out, match{m[0], covered, scoreSecret})
	}
	return out
}

var jwtPattern = regexp.MustCompile(`eyJ[A-Za-z0-9_\-]{5,}\.[A-Za-z0-9_\-]{5,}\.[A-Za-z0-9_\-]*`)

func findJWTs(text string) []match {
	return tokensApart(text, jwtPattern, func(token string) bool {
		header, _, _ := strings.Cut(token, ".")
		data, err := base64.RawURLEncoding.DecodeString(header)
		var fields struct {
			Alg string `json:"alg"`
		}
		return err == nil && json.Unmarshal(data, &fields) == nil && fields.Alg != ""
	})
}

// connectionPattern finds a URI that carries a password.
var connectionPattern = regexp.MustCompile("(?i)[a-z][a-z0-9+.\\-]{1,20}://[^\\s\"'<>`/@:]*:[^\\s\"'<>`/]+@[^\\s\"'<>`]+")

func findConnections(text string) []match {
	var out []match
	for _, m := range connectionPattern.FindAllStringIndex(text, -1) {
		uri := strings.TrimRight(text[m[0]:m[1]], ".,;:!?)]}")
		if wordBefore(text, m[0]) || strings.Contains(uri, ":${") {
			continue
		}
		out = append(out, match{m[0], m[0] + len(uri), scoreDB})
	}
	return out
}
