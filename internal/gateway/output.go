package gateway

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
)

// Output scanning (plan 8.4, step 8 of 8.6). The answer of the model is read
// with the same detectors as the request, so the enabled and custom detectors
// of the admin apply, and secrets are always checked. Only data that was not in
// the request counts: what the model was given and writes back is restored on
// purpose.
//
// Monitor mode records what is found. Balanced mode hides new data with tokens
// that are not restorable, and goes on when the check fails. Strict mode does the
// same on the whole answer, so a stream is held until it ends, and refuses the
// answer when the check fails. Only types and counts are kept, never values.

const (
	warnOutputCheck = "output_check_failed"
	// warnOutputUnchecked marks an answer too large to hold for a check.
	warnOutputUnchecked = "output_not_checked"

	defaultOutputBuffer = 8 << 20
)

// maxOutputBuffer is the most text of one answer that is held for a check.
// Tests lower it.
var maxOutputBuffer = defaultOutputBuffer //nolint:gochecknoglobals // a limit that tests lower

// normalizeValue makes values of the request and of the answer comparable.
func normalizeValue(v string) string {
	return strings.ToLower(strings.Join(strings.Fields(v), " "))
}

// outputText is one text of an answer. set puts back the text after the
// check, and may be nil.
type outputText struct {
	text   string
	asJSON bool // arguments of a call, which are JSON in a string
	set    func(string)
}

type outputLeaf struct {
	text string
	set  func(string)
}

// walkStrings visits every string and number of a decoded JSON value.
func walkStrings(node any, set func(any), add func(string, func(string))) {
	switch n := node.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(n)) {
			walkStrings(n[key], func(v any) { n[key] = v }, add)
		}
	case []any:
		for i := range n {
			walkStrings(n[i], func(v any) { n[i] = v }, add)
		}
	case string:
		add(n, func(s string) { set(s) })
	case json.Number:
		add(n.String(), func(s string) { set(s) })
	}
}

// screen checks the texts of an answer, records what is new in it, and hides
// that unless the mode only watches. It returns an error only when strict mode
// has to refuse the answer.
func (g *Gateway) screen(ctx context.Context, ex *exchange, items []*outputText) error {
	var leaves []outputLeaf
	var finish []func()
	for _, it := range items {
		if it.text == "" {
			continue
		}
		set := it.set
		if set == nil {
			set = func(string) {}
		}
		if it.asJSON {
			if tree, err := decodeTree([]byte(it.text)); err == nil {
				holder, dirty := tree, false
				walkStrings(tree, func(v any) { holder = v }, func(s string, put func(string)) {
					leaves = append(leaves, outputLeaf{text: s, set: func(v string) { put(v); dirty = true }})
				})
				finish = append(finish, func() {
					if !dirty {
						return
					}
					if encoded, err := encodeTree(holder); err == nil {
						set(string(encoded))
					}
				})
				continue
			}
		}
		leaves = append(leaves, outputLeaf{text: it.text, set: set})
	}
	if len(leaves) == 0 {
		return nil
	}

	texts := make([]string, len(leaves))
	for i, l := range leaves {
		texts[i] = l.text
	}
	found, err := g.deps.Privacy.Scan(ctx, texts)
	failed := err != nil || len(found.Failed) > 0 || len(found.Texts) != len(leaves) || len(found.Nested) != len(leaves)
	if failed {
		// Counts only, as the detectors never see what is logged.
		g.deps.Logger.WarnContext(ctx, "output check incomplete", slog.Int("failed_detectors", len(found.Failed)))
		if isStrict(ex) {
			return blocked(policy.CodeCheckUnavailable, "The response cannot be checked")
		}
		ex.warnings = appendOnce(ex.warnings, warnOutputCheck)
		if err != nil || len(found.Texts) != len(leaves) || len(found.Nested) != len(leaves) {
			return nil
		}
	}

	observe := ex.principal.Mode == policy.ModeMonitor
	secret := ex.principal.TokenSecret
	scratch := privacy.Mapping{}
	for i, l := range leaves {
		fresh := ex.fresh(l.text, found.Texts[i])
		if len(fresh) > 0 && !observe {
			if len(secret) > 0 {
				l.set(g.deps.Privacy.Tokenize(l.text, fresh, secret, scratch))
			} else {
				l.set(privacy.Mask(l.text, fresh))
			}
		}
		// A value can be in both lists, and is counted once.
		seen := map[privacy.Span]bool{}
		for _, s := range slices.Concat(fresh, ex.fresh(l.text, found.Nested[i])) {
			key := privacy.Span{Type: s.Type, Start: s.Start, End: s.End}
			if !seen[key] {
				seen[key] = true
				if ex.outputCounts == nil {
					ex.outputCounts = map[string]int{}
				}
				ex.outputCounts[s.Type]++
			}
		}
	}
	for _, f := range finish {
		f()
	}
	return nil
}

// fresh keeps the spans of a text whose value was not in the request.
func (ex *exchange) fresh(text string, spans []privacy.Span) []privacy.Span {
	var out []privacy.Span
	for _, s := range spans {
		if s.Start < 0 || s.End > len(text) || s.Start >= s.End {
			continue
		}
		if !ex.privacy.known[normalizeValue(text[s.Start:s.End])] {
			out = append(out, s)
		}
	}
	return out
}

func isStrict(ex *exchange) bool {
	return ex.principal.Mode == policy.ModeStrict
}

func appendOnce(list []string, v string) []string {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

// outputDetections is what the answer held that the request did not.
func (ex *exchange) outputDetections() []audit.Detection {
	out := make([]audit.Detection, 0, len(ex.outputCounts))
	for _, name := range slices.Sorted(maps.Keys(ex.outputCounts)) {
		out = append(out, audit.Detection{Type: name, Count: ex.outputCounts[name]})
	}
	return out
}

// screenResponse checks a whole answer.
func (g *Gateway) screenResponse(ctx context.Context, ex *exchange, res *providers.ChatResponse) error {
	var items []*outputText
	text := func(p *string, asJSON bool) {
		if p != nil {
			items = append(items, &outputText{text: *p, asJSON: asJSON, set: func(s string) { *p = s }})
		}
	}
	for i := range res.Choices {
		m := &res.Choices[i].Message
		text(m.Content.Text, false)
		for j := range m.Content.Parts {
			text(m.Content.Parts[j].Text, false)
		}
		text(m.Refusal, false)
		for j := range m.ToolCalls {
			args := &m.ToolCalls[j].Function.Arguments
			items = append(items, &outputText{text: *args, asJSON: true, set: func(s string) { *args = s }})
		}
	}
	return g.screen(ctx, ex, items)
}

// outputBuffer gathers the texts of a stream, by place, until it ends.
type outputBuffer struct {
	keep  bool // hold the pieces, so that they can be changed
	size  int
	over  bool // too large to hold
	order []textKey
	texts map[textKey]*streamText
}

type streamText struct {
	text   strings.Builder
	asJSON bool
	pieces []*string
}

func newOutputBuffer(keep bool) *outputBuffer {
	return &outputBuffer{keep: keep, texts: map[textKey]*streamText{}}
}

func (b *outputBuffer) add(key textKey, piece *string, asJSON bool) {
	if piece == nil || b.over {
		return
	}
	if b.size += len(*piece); b.size > maxOutputBuffer {
		b.over = true
		return
	}
	t := b.texts[key]
	if t == nil {
		t = &streamText{asJSON: asJSON}
		b.texts[key] = t
		b.order = append(b.order, key)
	}
	t.text.WriteString(*piece)
	if b.keep {
		t.pieces = append(t.pieces, piece)
	}
}

// addChunk adds the texts of a chunk, after its tokens were restored.
func (b *outputBuffer) addChunk(chunk *providers.ChatChunk) {
	for i := range chunk.Choices {
		choice := &chunk.Choices[i]
		delta := &choice.Delta
		b.add(textKey{choice: choice.Index, field: "content"}, delta.Content, false)
		b.add(textKey{choice: choice.Index, field: "refusal"}, delta.Refusal, false)
		for j := range delta.ToolCalls {
			call := &delta.ToolCalls[j]
			piece := &call.Function.Arguments
			b.add(callKey(choice.Index, call, j), piece, true)
		}
	}
}

// items turns what was gathered into texts to check. The first piece of a text
// gets the checked text, and the others are emptied.
func (b *outputBuffer) items() []*outputText {
	out := make([]*outputText, 0, len(b.order))
	for _, key := range b.order {
		t := b.texts[key]
		it := &outputText{text: t.text.String(), asJSON: t.asJSON}
		if pieces := t.pieces; len(pieces) > 0 {
			it.set = func(s string) {
				for i, p := range pieces {
					if i == 0 {
						*p = s
					} else {
						*p = ""
					}
				}
			}
		}
		out = append(out, it)
	}
	return out
}
