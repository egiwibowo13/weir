package detectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// PackNER is the pack of the detector backed by the NER service.
const PackNER = "ner"

const (
	nerThreshold = 0.6
	// Below every pattern and the dictionary, as a model is less certain than
	// they are.
	scoreNER    = 0.4
	nerChunk    = 5000 // characters per call, so a long text fits the time limit
	nerMaxReply = 8 << 20
)

// FreeText reports whether a type names free text, such as a name. Such a span
// can be cut down to the part another span does not cover.
func FreeText(kind string) bool { return kind == "PERSON" || kind == "ORG" || kind == "ADDRESS" }

var errNERReply = errors.New("detectors: unexpected answer from the NER service")

type ner struct {
	url     string
	timeout time.Duration // per call
	client  *http.Client
}

// NewNER returns the detector for people, organizations and addresses, which
// asks the NER service at baseURL.
func NewNER(baseURL string, timeout time.Duration) Detector {
	return &ner{
		url: strings.TrimRight(baseURL, "/") + "/analyze", timeout: timeout,
		// The text must not follow a redirect to another host.
		client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

func (n *ner) ID() string   { return "NER" }
func (n *ner) Pack() string { return PackNER }

// Detect implements Detector.
func (n *ner) Detect(ctx context.Context, text string) ([]Span, error) {
	out, err := n.DetectAll(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

// Budget is how long DetectAll may take: one call timeout for every call, and
// one to spare. A service that hangs is still found after one timeout, as the
// first failed call ends the scan.
func (n *ner) Budget(texts []string) time.Duration {
	return n.timeout * time.Duration(len(pack(texts))+1)
}

// DetectAll scans all texts, packing short ones into one call. A call per chat
// message would spend the time limit on a long conversation.
func (n *ner) DetectAll(ctx context.Context, texts []string) ([][]Span, error) {
	out := make([][]Span, len(texts))
	for _, call := range pack(texts) {
		var joined strings.Builder
		starts := make([]int, len(call)) // of each piece within joined
		for i, p := range call {
			if i > 0 {
				joined.WriteString(separator)
			}
			starts[i] = joined.Len()
			joined.WriteString(texts[p.text][p.from:p.to])
		}
		spans, err := n.analyze(ctx, joined.String())
		if err != nil {
			return nil, err
		}
		for _, s := range spans {
			for i, p := range call {
				// An entity that runs over a separator is cut at it.
				from := max(s.Start-starts[i], 0) + p.from
				to := min(s.End-starts[i], p.to-p.from) + p.from
				if from >= to || strings.TrimSpace(texts[p.text][from:to]) == "" {
					continue
				}
				found := s
				found.Start, found.End = from, to
				out[p.text] = append(out[p.text], found)
			}
		}
	}
	return out, nil
}

const separator = "\n\n"

// piece is a part of one text that goes into a call.
type piece struct{ text, from, to int }

// pack groups the chunks of all texts into calls of at most nerChunk
// characters, separators included. Blank chunks are left out.
func pack(texts []string) [][]piece {
	var calls [][]piece
	size := 0
	for t, text := range texts {
		for from := 0; from < len(text); {
			chunk := nextChunk(text[from:])
			to := from + len(chunk)
			if strings.TrimSpace(chunk) != "" {
				n := utf8.RuneCountInString(chunk)
				if len(calls) == 0 || size+len(separator)+n > nerChunk {
					calls, size = append(calls, nil), n
				} else {
					size += len(separator) + n
				}
				calls[len(calls)-1] = append(calls[len(calls)-1], piece{t, from, to})
			}
			from = to
		}
	}
	return calls
}

// nextChunk returns the start of text, at most nerChunk characters, cut after a
// line or a space when there is one.
func nextChunk(text string) string {
	count := 0
	for i := range text {
		if count == nerChunk {
			head := text[:i]
			if cut := strings.LastIndexByte(head, '\n'); cut > len(head)/2 {
				return head[:cut+1]
			}
			if cut := strings.LastIndexByte(head, ' '); cut > 0 {
				return head[:cut+1]
			}
			return head
		}
		count++
	}
	return text
}

// analyze asks for one chunk. The service counts characters, spans count bytes.
func (n *ner) analyze(ctx context.Context, text string) ([]Span, error) {
	ctx, cancel := context.WithTimeout(ctx, n.timeout)
	defer cancel()
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return nil, fmt.Errorf("detectors: ner request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("detectors: ner request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := n.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("detectors: ner: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("detectors: ner status %d", res.StatusCode)
	}
	var reply struct {
		Entities []struct {
			Type  string  `json:"type"`
			Start int     `json:"start"`
			End   int     `json:"end"`
			Score float64 `json:"score"`
		} `json:"entities"`
	}
	// The body is not put in the error, as it could quote the text.
	if json.NewDecoder(io.LimitReader(res.Body, nerMaxReply)).Decode(&reply) != nil || reply.Entities == nil {
		return nil, errNERReply
	}

	offsets := make([]int, 0, utf8.RuneCountInString(text)+1) // byte offset of each character
	for i := range text {
		offsets = append(offsets, i)
	}
	offsets = append(offsets, len(text))

	var out []Span
	for _, e := range reply.Entities {
		if e.Score < nerThreshold || !FreeText(e.Type) {
			continue
		}
		if e.Start < 0 || e.End >= len(offsets) || e.Start >= e.End {
			return nil, errNERReply
		}
		out = append(out, Span{Type: e.Type, Start: offsets[e.Start], End: offsets[e.End], Score: scoreNER})
	}
	return out, nil
}
