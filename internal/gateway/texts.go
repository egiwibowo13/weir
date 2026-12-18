package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egiwibowo13/weir/internal/modules/privacy"
)

// A request is read as a JSON tree, so that every text in it is checked,
// fields Weir does not know included. It is then built again from the tree, so
// nothing reaches a provider that was not read.
//
// Everything is scanned: every string, every number and every field name. The
// only exceptions are constants of the API, which cannot carry data: a field
// name of the API, or a value that is one of the few a field allows.

// leaf is one text of a request.
type leaf struct {
	// text is what is scanned: the value, after the name of its field where
	// that name can tell the detectors what the value is.
	text   string
	prefix int // bytes of the name in text
	// identifier marks a name of a function, call or field. The NER service
	// takes many of those for people and places, which would break the request.
	identifier bool
	set        func(string)
	// remove drops the field, for one that cannot hold a token.
	remove func()
}

func (l *leaf) value() string { return l.text[l.prefix:] }

// detections keeps the parts of spans that are in the value, counted from its
// start.
func (l *leaf) detections(spans []privacy.Span) []privacy.Span {
	var out []privacy.Span
	for _, s := range spans {
		if l.identifier && (s.Type == "PERSON" || s.Type == "ORG" || s.Type == "ADDRESS") {
			continue
		}
		if s.End > l.prefix {
			s.Start, s.End = max(s.Start-l.prefix, 0), s.End-l.prefix
			out = append(out, s)
		}
	}
	return out
}

// segment is one step to a value: a field name or a place in a list. Names can
// hold any character, so a path is never joined into one string.
type segment struct {
	name string
	item bool
}

type collector struct {
	leaves []*leaf
	// finish encodes JSON held in a string again, after its leaves are set.
	// Inner ones come before the ones that hold them.
	finish []func()
	path   []segment
	// part and role are of the content part and message being read.
	part, role string
}

// vocabulary lists the field names of the API and of JSON schema. Such a name
// carries no data, and says nothing about its value.
var vocabulary = set(
	"$defs", "$ref", "$schema", "additionalProperties", "allOf", "anyOf", "arguments", "audio", "const", "content",
	"data", "default", "definitions", "description", "detail", "dimensions", "encoding_format", "enum", "examples",
	"file", "file_data", "file_id", "filename", "format", "frequency_penalty", "function", "function_call", "id",
	"image_url", "include_usage", "input", "input_audio", "items", "json_schema", "logit_bias", "logprobs",
	"max_completion_tokens", "max_tokens", "maxItems", "maxLength", "maximum", "messages", "metadata", "minItems",
	"minLength", "minimum", "modalities", "model", "n", "name", "oneOf", "parallel_tool_calls", "parameters",
	"pattern", "prediction", "presence_penalty", "properties", "reasoning_effort", "refusal", "required",
	"response_format", "role", "schema", "seed", "service_tier", "stop", "store", "strict", "stream",
	"stream_options", "temperature", "text", "title", "tool_call_id", "tool_calls", "tool_choice", "tools",
	"top_logprobs", "top_p", "type", "url", "user",
)

// numericFields are the top level fields that must stay numbers.
var numericFields = set(
	"dimensions", "frequency_penalty", "max_completion_tokens", "max_tokens", "min_p", "n", "presence_penalty",
	"repetition_penalty", "seed", "temperature", "top_k", "top_logprobs", "top_p",
)

func set(values ...string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, v := range values {
		out[v] = true
	}
	return out
}

// at reports whether the current path is the given one, where "[]" is any place
// in a list.
func (c *collector) at(names ...string) bool {
	return len(c.path) == len(names) && c.under(names...)
}

// under reports whether the current path starts with the given one.
func (c *collector) under(names ...string) bool {
	if len(c.path) < len(names) {
		return false
	}
	for i, name := range names {
		if s := c.path[i]; s.item != (name == "[]") || (!s.item && s.name != name) {
			return false
		}
	}
	return true
}

// inSchema reports whether the current value is part of a JSON schema.
func (c *collector) inSchema() bool {
	return c.under("tools", "[]", "function", "parameters") || c.under("response_format", "json_schema", "schema")
}

// constant reports whether value is one of the constants its field allows, or
// the model, which the route replaces.
func (c *collector) constant(name, value string) bool {
	switch {
	case c.at("model"):
		return true
	case c.at("messages", "[]", "role"):
		return set("system", "developer", "user", "assistant", "tool", "function")[value]
	case c.at("messages", "[]", "content", "[]", "type"):
		return set("text", "refusal", "image_url", "input_audio", "file")[value]
	case c.at("messages", "[]", "tool_calls", "[]", "type"), c.at("tools", "[]", "type"), c.at("tool_choice", "type"):
		return value == "function"
	case c.at("tool_choice"):
		return set("auto", "none", "required")[value]
	case c.at("response_format", "type"):
		return set("text", "json_object", "json_schema")[value]
	case c.at("encoding_format"):
		return set("float", "base64")[value]
	case name == "type" && c.inSchema():
		return set("object", "string", "number", "integer", "boolean", "array", "null")[value]
	}
	return false
}

var identifierShape = regexp.MustCompile(`^[A-Za-z0-9_.:\-]{1,128}$`)

// identifier reports whether the current value names a function, call or field.
func (c *collector) identifier(value string) bool {
	named := c.at("messages", "[]", "tool_call_id") || c.at("messages", "[]", "tool_calls", "[]", "id") ||
		c.at("messages", "[]", "tool_calls", "[]", "function", "name") || c.at("messages", "[]", "function_call", "name") ||
		c.at("tools", "[]", "function", "name") || c.at("tool_choice", "function", "name") ||
		c.at("response_format", "json_schema", "name") ||
		(c.inSchema() && len(c.path) > 1 && c.path[len(c.path)-2].name == "required")
	return named && identifierShape.MatchString(value)
}

// attached reports whether the current value is the bytes of an attachment,
// which no detector can read. It counts only inside a part of that type, which
// is refused or warned about.
func (c *collector) attached(value string) bool {
	switch {
	case c.part == "image_url" && c.at("messages", "[]", "content", "[]", "image_url", "url"):
		return strings.HasPrefix(value, "data:")
	case c.part == "input_audio":
		return c.at("messages", "[]", "content", "[]", "input_audio", "data")
	case c.part == "file":
		return c.at("messages", "[]", "content", "[]", "file", "file_data")
	}
	return false
}

// fieldContext is the field name put before a value. It is cut short, as every item
// of a list repeats it.
func fieldContext(name string) string {
	const limit = 64
	if name == "" || vocabulary[name] {
		return ""
	}
	if len(name) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(name[cut]) {
			cut--
		}
		name = name[:cut]
	}
	return name + ": "
}

func (c *collector) add(value, name string, set func(string), identifier bool) {
	prefix := fieldContext(name)
	c.leaves = append(c.leaves, &leaf{text: prefix + value, prefix: len(prefix), set: set, identifier: identifier})
}

func (c *collector) descend(s segment, node any, name string, set func(any), remove func()) {
	c.path = append(c.path, s)
	c.walk(node, name, set, remove)
	c.path = c.path[:len(c.path)-1]
}

// walk collects the texts under node, which is the value of the field name.
func (c *collector) walk(node any, name string, set func(any), remove func()) {
	switch n := node.(type) {
	case map[string]any:
		outer := c.part
		if c.at("messages", "[]") {
			c.role, _ = n["role"].(string)
		}
		if c.at("messages", "[]", "content", "[]") {
			c.part, _ = n["type"].(string)
		}
		taken := map[string]int{} // next suffix for a name used twice
		for _, key := range slices.Sorted(maps.Keys(n)) {
			c.descend(segment{name: key}, n[key], key, func(v any) { n[key] = v }, func() { delete(n, key) })
			if !vocabulary[key] && key != "" {
				c.add(key, "", func(renamed string) { rename(n, taken, key, renamed) }, identifierShape.MatchString(key))
			}
		}
		c.part = outer
	case []any:
		for i := range n {
			c.descend(segment{item: true}, n[i], name, func(v any) { n[i] = v }, nil)
		}
	case string:
		c.text(n, name, set, remove)
	case json.Number:
		if len(c.path) > 1 || !numericFields[name] {
			c.add(n.String(), name, func(s string) { set(s) }, false)
		}
	}
}

// rename moves a field, never over another one. next holds the suffix to try
// first for a name, so that many equal names stay quick.
func rename(object map[string]any, next map[string]int, from, to string) {
	value := object[from]
	delete(object, from)
	name := to
	for i := max(next[to], 2); ; i++ {
		if _, used := object[name]; !used {
			next[to] = i
			break
		}
		name = to + " " + strconv.Itoa(i)
	}
	object[name] = value
}

func (c *collector) text(value, name string, set func(any), remove func()) {
	replace := func(s string) { set(s) }
	switch {
	case value == "" || c.constant(name, value) || c.attached(value):
	case name == "arguments":
		// The arguments of a call are JSON inside a string.
		decoded, err := decodeTree([]byte(value))
		if err != nil {
			c.add(value, "", replace, false)
			return
		}
		holder := decoded
		c.descend(segment{name: "\x00decoded"}, decoded, "", func(v any) { holder = v }, nil)
		c.finish = append(c.finish, func() {
			if encoded, err := encodeTree(holder); err == nil {
				set(string(encoded))
			}
		})
	case c.at("messages", "[]", "name") && (c.role == "function" || c.role == "tool"):
		c.add(value, "", replace, identifierShape.MatchString(value))
	case c.at("messages", "[]", "name"):
		c.leaves = append(c.leaves, &leaf{text: value, set: func(string) {}, remove: remove})
	default:
		c.add(value, name, replace, c.identifier(value))
	}
}

func (c *collector) texts() []string {
	out := make([]string, len(c.leaves))
	for i, l := range c.leaves {
		out[i] = l.text
	}
	return out
}

// decodeTree reads one JSON value, keeping numbers as written.
func decodeTree(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var out any
	if err := decoder.Decode(&out); err != nil {
		return nil, errors.New("gateway: not JSON")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("gateway: not one JSON value")
	}
	return out, nil
}

// encodeTree writes tokens as they are, not as < escapes.
func encodeTree(v any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		return nil, errors.New("gateway: encode JSON")
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// attachments reports whether a message holds content that is not text, which
// cannot be checked.
func attachments(tree map[string]any) bool {
	messages, _ := tree["messages"].([]any)
	for _, m := range messages {
		message, _ := m.(map[string]any)
		if message["audio"] != nil {
			return true
		}
		parts, _ := message["content"].([]any)
		for _, p := range parts {
			part, _ := p.(map[string]any)
			if kind := part["type"]; kind != "text" && kind != "refusal" {
				return true
			}
		}
	}
	return false
}
