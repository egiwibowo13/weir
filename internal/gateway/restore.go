package gateway

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/weirhq/weir/internal/modules/catalog/providers"
	"github.com/weirhq/weir/internal/modules/privacy"
)

// restoreResponse puts the values back into every text of a response.
func (g *Gateway) restoreResponse(res *providers.ChatResponse, m privacy.Mapping) error {
	if len(m) == 0 {
		return nil
	}
	data, err := json.Marshal(res)
	if err != nil {
		return fmt.Errorf("gateway: encode response: %w", err)
	}
	tree, err := decodeTree(data)
	if err != nil {
		return err
	}
	if data, err = json.Marshal(g.restoreTree(tree, "", m)); err != nil {
		return fmt.Errorf("gateway: encode response: %w", err)
	}
	*res = providers.ChatResponse{}
	if err := json.Unmarshal(data, res); err != nil {
		return fmt.Errorf("gateway: decode response: %w", err)
	}
	return nil
}

func (g *Gateway) restoreTree(node any, name string, m privacy.Mapping) any {
	switch n := node.(type) {
	case map[string]any:
		for key, v := range n {
			n[key] = g.restoreTree(v, key, m)
		}
	case []any:
		for i, v := range n {
			n[i] = g.restoreTree(v, name, m)
		}
	case string:
		// Values are put into decoded JSON, so that a quote in one of them
		// cannot break the arguments.
		if name == "arguments" {
			if decoded, err := decodeTree([]byte(n)); err == nil {
				if encoded, err := encodeTree(g.restoreTree(decoded, "", m)); err == nil {
					return string(encoded)
				}
			}
		}
		restored, _ := g.deps.Privacy.Restore(n, m)
		return restored
	}
	return node
}

// streamState restores a streamed response. Each text that grows over several
// chunks needs its own restorer.
type streamState struct {
	mapping privacy.Mapping
	escaped privacy.Mapping // for arguments, which arrive as pieces of JSON
	texts   map[textKey]*privacy.StreamRestorer
	last    providers.ChatChunk // the fields a closing chunk needs
}

type textKey struct {
	choice int
	field  string // "content", "refusal", "call" or "extra:" and a name
	call   int
}

func newStreamState(m privacy.Mapping) *streamState {
	escaped := privacy.Mapping{}
	for token, value := range m {
		if encoded, err := encodeTree(value); err == nil {
			escaped[token] = strings.TrimSuffix(strings.TrimPrefix(string(encoded), `"`), `"`)
		}
	}
	return &streamState{mapping: m, escaped: escaped, texts: map[textKey]*privacy.StreamRestorer{}}
}

func (s *streamState) write(key textKey, text string) string {
	r := s.texts[key]
	if r == nil {
		m := s.mapping
		if key.field == "call" {
			m = s.escaped
		}
		r = privacy.NewStreamRestorer(m)
		s.texts[key] = r
	}
	return r.Write(text)
}

// restore changes the texts of a chunk, and adds what was held back when a
// choice ends.
func (s *streamState) restore(chunk *providers.ChatChunk) {
	if len(s.mapping) == 0 {
		return
	}
	s.last = providers.ChatChunk{ID: chunk.ID, Object: chunk.Object, Created: chunk.Created, Model: chunk.Model}
	for i := range chunk.Choices {
		choice := &chunk.Choices[i]
		delta := &choice.Delta
		if delta.Content != nil {
			text := s.write(textKey{choice: choice.Index, field: "content"}, *delta.Content)
			delta.Content = &text
		}
		if delta.Refusal != nil {
			text := s.write(textKey{choice: choice.Index, field: "refusal"}, *delta.Refusal)
			delta.Refusal = &text
		}
		for j := range delta.ToolCalls {
			call := &delta.ToolCalls[j]
			call.Function.Arguments = s.write(callKey(choice.Index, call, j), call.Function.Arguments)
		}
		for name, raw := range delta.Extra {
			var text string
			if json.Unmarshal(raw, &text) != nil {
				continue
			}
			if encoded, err := json.Marshal(s.write(textKey{choice: choice.Index, field: "extra:" + name}, text)); err == nil {
				delta.Extra[name] = encoded
			}
		}
		if choice.FinishReason != nil {
			s.flush(choice.Index, delta)
		}
	}
}

func callKey(choice int, call *providers.ToolCall, position int) textKey {
	if call.Index != nil {
		position = *call.Index
	}
	return textKey{choice: choice, field: "call", call: position}
}

// flush appends to delta what is still held for a choice.
func (s *streamState) flush(choice int, delta *providers.Delta) {
	keys := slices.SortedFunc(maps.Keys(s.texts), func(a, b textKey) int {
		if a.field != b.field {
			return strings.Compare(a.field, b.field)
		}
		return a.call - b.call
	})
	for _, key := range keys {
		if key.choice != choice {
			continue
		}
		rest := s.texts[key].Flush()
		delete(s.texts, key)
		if rest == "" {
			continue
		}
		appendTo := func(p **string) {
			if *p != nil {
				rest = **p + rest
			}
			*p = &rest
		}
		switch key.field {
		case "content":
			appendTo(&delta.Content)
		case "refusal":
			appendTo(&delta.Refusal)
		case "call":
			at := slices.IndexFunc(delta.ToolCalls, func(c providers.ToolCall) bool { return c.Index != nil && *c.Index == key.call })
			if at < 0 {
				index := key.call
				delta.ToolCalls = append(delta.ToolCalls, providers.ToolCall{Index: &index})
				at = len(delta.ToolCalls) - 1
			}
			delta.ToolCalls[at].Function.Arguments += rest
		default:
			name := strings.TrimPrefix(key.field, "extra:")
			var before string
			if raw, ok := delta.Extra[name]; ok {
				_ = json.Unmarshal(raw, &before) // it was encoded from a string
			}
			if encoded, err := json.Marshal(before + rest); err == nil {
				if delta.Extra == nil {
					delta.Extra = providers.Extra{}
				}
				delta.Extra[name] = encoded
			}
		}
	}
}

// closing returns a chunk with what is held for choices that never said they
// finished, or nil.
func (s *streamState) closing() *providers.ChatChunk {
	var choices []int
	for key := range s.texts {
		choices = append(choices, key.choice)
	}
	slices.Sort(choices)
	out := s.last
	for _, index := range slices.Compact(choices) {
		var delta providers.Delta
		s.flush(index, &delta)
		if delta.Content != nil || delta.Refusal != nil || delta.ToolCalls != nil || delta.Extra != nil {
			out.Choices = append(out.Choices, providers.ChunkChoice{Index: index, Delta: delta})
		}
	}
	if out.Choices == nil {
		return nil
	}
	return &out
}
