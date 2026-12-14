package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/weirhq/weir/internal/modules/privacy"
)

// A request is read as a JSON tree, so that every text in it is checked,
// fields Weir does not know included. It is then built again from the tree, so
// nothing reaches a provider that was not read.

// leaf is one text of a request.
type leaf struct {
	// text is what is scanned: the value, after the name of its field where
	// that name can tell the detectors what the value is.
	text   string
	prefix int // bytes of the name in text
	set    func(string)
	// remove drops the field, for one that cannot hold a token.
	remove func()
}

func (l *leaf) value() string { return l.text[l.prefix:] }

// detections keeps the parts of spans that are in the value, counted from its
// start.
func (l *leaf) detections(spans []privacy.Span) []privacy.Span {
	var out []privacy.Span
	for _, s := range spans {
		if s.End > l.prefix {
			s.Start, s.End = max(s.Start-l.prefix, 0), s.End-l.prefix
			out = append(out, s)
		}
	}
	return out
}

type collector struct {
	leaves []*leaf
	// finish runs after the leaves are set, to encode JSON held in a string.
	finish []func()
}

// topFields are the request fields whose meaning Weir knows.
var topFields = []string{
	"model", "messages", "tools", "tool_choice", "response_format", "stop", "stream", "stream_options",
	"max_tokens", "max_completion_tokens", "temperature", "top_p", "input", "encoding_format", "dimensions",
}

// structural are the places that hold names of the API or of functions, which
// must stay as they are.
var structural = []string{
	"model", "encoding_format", "tool_choice",
	"messages.[].role", "messages.[].tool_call_id", "messages.[].content.[].type",
	"messages.[].tool_calls.[].id", "messages.[].tool_calls.[].type", "messages.[].tool_calls.[].function.name",
	"messages.[].function_call.name",
	"tools.[].type", "tools.[].function.name", "tool_choice.type", "tool_choice.function.name",
	"response_format.type", "response_format.json_schema.name",
}

// binary are the places of attached files, which no detector can read.
var binary = []string{"messages.[].content.[].input_audio.data", "messages.[].content.[].file.file_data"}

func isSchema(path string) bool {
	return strings.HasPrefix(path, "tools.[].function.parameters.") || strings.HasPrefix(path, "response_format.json_schema.schema.")
}

// walk collects the texts under node. free marks data of unknown shape, where
// field names are context for the detectors and may hold data themselves.
func (c *collector) walk(node any, path, name string, free bool, set func(any), remove func()) {
	switch n := node.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(n)) {
			child, childFree := key, free
			if path == "" {
				childFree = free || !slices.Contains(topFields, key)
			} else {
				child = path + "." + key
			}
			c.walk(n[key], child, key, childFree, func(v any) { n[key] = v }, func() { delete(n, key) })
			if free {
				c.leaves = append(c.leaves, &leaf{text: key, set: func(renamed string) {
					value := n[key]
					delete(n, key)
					n[renamed] = value
				}})
			}
		}
	case []any:
		for i := range n {
			c.walk(n[i], path+".[]", name, free, func(v any) { n[i] = v }, nil)
		}
	case string:
		c.text(n, path, name, free, set, remove)
	case json.Number:
		// Only numbers nested in unknown data: those of the API stay numbers.
		if free && strings.Contains(path, ".") {
			c.add(n.String(), name, set)
		}
	}
}

// add adds a value of unknown meaning, scanned after the name of its field.
func (c *collector) add(value, name string, set func(any)) {
	prefix := ""
	if name != "" {
		prefix = name + ": "
	}
	c.leaves = append(c.leaves, &leaf{text: prefix + value, prefix: len(prefix), set: func(s string) { set(s) }})
}

func (c *collector) text(value, path, name string, free bool, set func(any), remove func()) {
	switch {
	case value == "", slices.Contains(structural, path), slices.Contains(binary, path):
	case isSchema(path) && (name == "type" || name == "required"):
	case path == "messages.[].content.[].image_url.url" && strings.HasPrefix(value, "data:"):
	case name == "arguments":
		// The arguments of a call are JSON inside a string.
		decoded, err := decodeTree([]byte(value))
		switch decoded.(type) {
		case map[string]any, []any:
		default:
			err = errors.New("not an object")
		}
		if err != nil {
			c.add(value, "", set)
			return
		}
		holder := map[string]any{"arguments": decoded}
		c.walk(decoded, "arguments", "", true, func(v any) { holder["arguments"] = v }, nil)
		c.finish = append(c.finish, func() {
			if encoded, err := encodeTree(holder["arguments"]); err == nil {
				set(string(encoded))
			}
		})
	case path == "messages.[].name":
		c.leaves = append(c.leaves, &leaf{text: value, set: func(string) {}, remove: remove})
	case free:
		c.add(value, name, set)
	default:
		c.leaves = append(c.leaves, &leaf{text: value, set: func(s string) { set(s) }})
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
