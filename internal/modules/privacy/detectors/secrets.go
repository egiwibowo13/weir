package detectors

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"regexp"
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

// providerKeys are the key formats of well known services.
var providerKeys = []*regexp.Regexp{
	regexp.MustCompile(`(?:AKIA|ASIA)[0-9A-Z]{16}`),                    // AWS
	regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{36,255}`),                // GitHub
	regexp.MustCompile(`github_pat_[A-Za-z0-9_]{22,255}`),              // GitHub
	regexp.MustCompile(`sk-[A-Za-z0-9_\-]{20,}`),                       // OpenAI and Anthropic
	regexp.MustCompile(`xox[abposr]-[A-Za-z0-9\-]{10,}`),               // Slack
	regexp.MustCompile(`xapp-\d-[A-Z0-9]+-\d+-[a-f0-9]+`),              // Slack
	regexp.MustCompile(`hooks\.slack\.com/services/[A-Za-z0-9/]{20,}`), // Slack webhook
	regexp.MustCompile(`(?:sk|rk)_(?:live|test)_[A-Za-z0-9]{16,}`),     // Stripe
	regexp.MustCompile(`whsec_[A-Za-z0-9]{24,}`),                       // Stripe
	regexp.MustCompile(`AIza[0-9A-Za-z_\-]{35}`),                       // Google
	regexp.MustCompile(`ya29\.[0-9A-Za-z_\-]{30,}`),                    // Google
	regexp.MustCompile(`GOCSPX-[A-Za-z0-9_\-]{28}`),                    // Google
	regexp.MustCompile(`wr_(?:live|test)_[A-Za-z0-9]{32}`),             // Weir
}

// assigned finds a value given to a name that says it is secret. Group 1 is the
// separator and group 2 the value.
var assigned = regexp.MustCompile(`(?i)(?:api[_\-]?key|secret[_\-]?(?:access[_\-]?)?key|client[_\-]?secret|secret|token|password|passwd|pwd|bearer|authorization|kata[ _]sandi)` +
	`["']?(\s*(?::=|=>|[:=])\s*|\s+(?:is|adalah)\s+|\s+)["'` + "`" + `]?([A-Za-z0-9+/_\-.=!@#$%^&*~]{8,})`)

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
	if strings.HasPrefix(value, "$") || strings.Contains(value, "://") || strings.Contains(strings.ToLower(value), "xxxx") {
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
	for _, pattern := range providerKeys {
		// A digit tells a key from a long hyphenated name.
		out = addApart(out, tokensApart(text, pattern, func(s string) bool { return strings.ContainsFunc(s, unicode.IsDigit) }))
	}
	if !mentions(text, secretNames...) {
		return out
	}
	var generic []match
	for _, m := range assigned.FindAllStringSubmatchIndex(text, -1) {
		start, end := m[4], m[5]
		end = start + len(strings.TrimRight(text[start:end], ".")) // keep "!", passwords end in it
		// After a bare space only a long value counts, as in "Bearer <token>".
		spaceOnly := strings.TrimSpace(text[m[2]:m[3]]) == ""
		if (spaceOnly && end-start < 16) || end-start < 8 || !looksRandom(text[start:end]) {
			continue
		}
		generic = append(generic, match{start, end, scoreSecret})
	}
	return addApart(out, generic)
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
