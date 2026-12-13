package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	openAIBaseURL    = "https://api.openai.com/v1"
	maxResponseBytes = 32 << 20
	maxErrorBytes    = 64 << 10
	maxEventBytes    = 4 << 20
)

// OpenAIConfig configures an OpenAI compatible provider.
type OpenAIConfig struct {
	Kind string // KindOpenAI, KindOllama or KindOpenAICompatible
	// BaseURL includes the version path, such as https://host/v1. For Ollama it
	// is the server address and /v1 is added. Empty means the OpenAI API.
	BaseURL string
	APIKey  string
	Client  *http.Client // nil uses NewHTTPClient
}

type openAI struct {
	kind, baseURL, apiKey string
	client                *http.Client
}

// NewOpenAI returns the adapter for OpenAI, Ollama and compatible servers.
func NewOpenAI(cfg OpenAIConfig) (Provider, error) {
	base := strings.TrimRight(cfg.BaseURL, "/")
	switch cfg.Kind {
	case KindOpenAI:
		if base == "" {
			base = openAIBaseURL
		}
	case KindOllama:
		if base != "" {
			base += "/v1"
		}
	case KindOpenAICompatible:
	default:
		return nil, fmt.Errorf("providers: kind %q is not OpenAI compatible", cfg.Kind)
	}
	if base == "" {
		return nil, fmt.Errorf("providers: %s needs a base URL", cfg.Kind)
	}
	client := cfg.Client
	if client == nil {
		client = NewHTTPClient()
	}
	return &openAI{kind: cfg.Kind, baseURL: base, apiKey: cfg.APIKey, client: client}, nil
}

// Kind implements Provider.
func (p *openAI) Kind() string { return p.kind }

// send performs the request. The caller closes the body of a successful answer.
func (p *openAI) send(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, errors.New("providers: cannot encode request")
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.baseURL+path, reader)
	if err != nil {
		return nil, fmt.Errorf("providers: build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	res, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("providers: call provider: %w", err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		defer func() { _ = res.Body.Close() }()
		data, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBytes)) // the status is enough if this fails
		upstream := parseError(data)
		if upstream == nil {
			upstream = &UpstreamError{}
		}
		upstream.Status = res.StatusCode
		return nil, upstream
	}
	return res, nil
}

// parseError returns nil when data is not an error object.
func parseError(data []byte) *UpstreamError {
	var body struct {
		Error *struct {
			Message string          `json:"message"`
			Type    string          `json:"type"`
			Code    json.RawMessage `json:"code"` // string or number
		} `json:"error"`
	}
	if json.Unmarshal(data, &body) != nil || body.Error == nil {
		return nil
	}
	var code string
	_ = json.Unmarshal(body.Error.Code, &code) // a numeric code is dropped
	return &UpstreamError{Message: body.Error.Message, Type: body.Error.Type, Code: code}
}

func (p *openAI) call(ctx context.Context, method, path string, body, out any) error {
	res, err := p.send(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("providers: read response: %w", err)
	}
	if len(data) > maxResponseBytes || json.Unmarshal(data, out) != nil {
		return ErrInvalidResponse
	}
	return nil
}

// Chat implements Provider.
func (p *openAI) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	req.Stream, req.StreamOptions = false, nil
	var out ChatResponse
	if err := p.call(ctx, http.MethodPost, "/chat/completions", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ChatStream implements Provider. The stream ends when ctx ends.
func (p *openAI) ChatStream(ctx context.Context, req ChatRequest) (ChatStream, error) {
	req.Stream = true
	res, err := p.send(ctx, http.MethodPost, "/chat/completions", req)
	if err != nil {
		return nil, err
	}
	return &sseStream{body: res.Body, reader: bufio.NewReader(res.Body)}, nil
}

// Embeddings implements Provider.
func (p *openAI) Embeddings(ctx context.Context, req EmbeddingsRequest) (*EmbeddingsResponse, error) {
	var out EmbeddingsResponse
	if err := p.call(ctx, http.MethodPost, "/embeddings", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Health implements Provider by listing models, which costs nothing.
func (p *openAI) Health(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	var out ModelList
	err := p.call(ctx, http.MethodGet, "/models", nil, &out)
	return time.Since(start), err
}

// sseStream reads server sent events.
type sseStream struct {
	body   io.ReadCloser
	reader *bufio.Reader
	done   bool
}

// event returns the data of the next event, joining multi line data.
func (s *sseStream) event() ([]byte, error) {
	var data []byte
	size := 0
	for {
		line, err := s.reader.ReadSlice('\n')
		size += len(line)
		if size > maxEventBytes {
			return nil, ErrInvalidResponse
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			// Collect a line longer than the buffer.
			long := bytes.Clone(line)
			for errors.Is(err, bufio.ErrBufferFull) && size <= maxEventBytes {
				line, err = s.reader.ReadSlice('\n')
				size += len(line)
				long = append(long, line...)
			}
			line = long
		}
		if err != nil {
			// The stream must end with [DONE], so any end here is a cut.
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return nil, fmt.Errorf("providers: read stream: %w", err)
		}
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			if data != nil {
				return data, nil
			}
			size = 0
			continue
		}
		// Comments and other fields such as "event:" are ignored.
		if value, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			if data != nil {
				data = append(data, '\n')
			}
			data = append(data, bytes.TrimPrefix(value, []byte(" "))...)
		}
	}
}

// Next implements ChatStream.
func (s *sseStream) Next() (*ChatChunk, error) {
	if s.done {
		return nil, io.EOF
	}
	data, err := s.event()
	if err != nil {
		return nil, err
	}
	if string(data) == "[DONE]" {
		s.done = true
		return nil, io.EOF
	}
	if upstream := parseError(data); upstream != nil {
		return nil, upstream
	}
	var chunk ChatChunk
	if json.Unmarshal(data, &chunk) != nil {
		return nil, ErrInvalidResponse
	}
	return &chunk, nil
}

// Close implements ChatStream.
func (s *sseStream) Close() error {
	if err := s.body.Close(); err != nil {
		return fmt.Errorf("providers: close stream: %w", err)
	}
	return nil
}
