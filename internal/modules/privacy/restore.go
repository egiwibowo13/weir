package privacy

import (
	"regexp"
	"strings"
)

// holdLimit is how much of a stream is held back while it could still become a
// token (plan 8.5). A mapping with longer tokens raises it.
const holdLimit = 64

// tokenPattern also matches a token whose case or delimiters a model changed.
var tokenPattern = regexp.MustCompile(`<<?([A-Za-z][A-Za-z0-9_]*)_([0-9a-fA-F]{8,12})>>?`)

// partialToken matches the start of a token that may still grow.
var partialToken = regexp.MustCompile(`^<<?(?:[A-Za-z][A-Za-z0-9_]*>?)?$`)

// Restore implements Tokenizer.
func (tokenizer) Restore(text string, m Mapping) (string, []string) {
	var unresolved []string
	listed := map[string]bool{} // an answer can hold very many unknown tokens
	out := tokenPattern.ReplaceAllStringFunc(text, func(found string) string {
		if value, ok := m[found]; ok { // untouched, whatever case its type has
			return value
		}
		parts := tokenPattern.FindStringSubmatch(found)
		if value, ok := m["<<"+strings.ToUpper(parts[1])+"_"+strings.ToLower(parts[2])+">>"]; ok {
			return value
		}
		if !listed[found] {
			listed[found] = true
			unresolved = append(unresolved, found)
		}
		return found
	})
	return out, unresolved
}

// StreamRestorer restores the tokens of a text that arrives in chunks. It is
// for one stream and not safe for concurrent use.
type StreamRestorer struct {
	mapping    Mapping
	limit      int
	held       string
	unresolved []string
	listed     map[string]bool
}

// NewStreamRestorer returns a restorer for the tokens of m.
func NewStreamRestorer(m Mapping) *StreamRestorer {
	limit := holdLimit
	for token := range m {
		limit = max(limit, len(token))
	}
	return &StreamRestorer{mapping: m, limit: limit, listed: map[string]bool{}}
}

// Write takes the next chunk and returns the text that is ready, restored. What
// could be the start of a token is kept for later.
func (r *StreamRestorer) Write(chunk string) string {
	text := r.held + chunk
	cut := len(text)
	if i := strings.LastIndexByte(text, '<'); i >= 0 {
		if i > 0 && text[i-1] == '<' {
			i--
		}
		if len(text)-i <= r.limit && partialToken.MatchString(text[i:]) {
			cut = i
		}
	}
	r.held = strings.Clone(text[cut:])
	return r.restore(text[:cut])
}

// Flush returns what is still held, at the end of the stream.
func (r *StreamRestorer) Flush() string {
	text := r.held
	r.held = ""
	return r.restore(text)
}

// Unresolved lists the tokens seen so far that are not in the mapping.
func (r *StreamRestorer) Unresolved() []string { return r.unresolved }

func (r *StreamRestorer) restore(text string) string {
	out, unresolved := tokenizer{}.Restore(text, r.mapping)
	for _, token := range unresolved {
		if !r.listed[token] {
			r.listed[token] = true
			r.unresolved = append(r.unresolved, token)
		}
	}
	return out
}
