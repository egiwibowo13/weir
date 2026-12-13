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
	var out []Span
	for offset := 0; offset < len(text); {
		chunk := nextChunk(text[offset:])
		if strings.TrimSpace(chunk) != "" {
			spans, err := n.analyze(ctx, chunk)
			if err != nil {
				return nil, err
			}
			for _, s := range spans {
				s.Start, s.End = s.Start+offset, s.End+offset
				out = append(out, s)
			}
		}
		offset += len(chunk)
	}
	return out, nil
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
