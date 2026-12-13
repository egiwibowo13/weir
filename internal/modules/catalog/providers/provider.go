// Package providers holds the adapters that call model providers. Every adapter
// speaks the OpenAI types of this package.
//
// Errors never contain the request, the response body or the credential,
// because providers often quote prompts back in error messages.
package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"
)

// Provider kinds.
const (
	KindOpenAI           = "openai"
	KindOllama           = "ollama"
	KindOpenAICompatible = "openai_compatible"
	KindAnthropic        = "anthropic"
)

// Provider calls one configured model provider.
type Provider interface {
	Kind() string
	Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error)
	ChatStream(ctx context.Context, req ChatRequest) (ChatStream, error)
	Embeddings(ctx context.Context, req EmbeddingsRequest) (*EmbeddingsResponse, error)
	Health(ctx context.Context) (latency time.Duration, err error)
}

// ChatStream yields chunks until io.EOF. Close must always be called.
type ChatStream interface {
	Next() (*ChatChunk, error)
	Close() error
}

// UpstreamError is an error answer of a provider.
type UpstreamError struct {
	Status int // HTTP status, 0 for an error event inside a stream
	Code   string
	Type   string
	// Message is the provider's text. It may quote the prompt: send it to the
	// caller of the request only, never log or store it.
	Message string
}

// Error implements error. It leaves out Message.
func (e *UpstreamError) Error() string {
	out := fmt.Sprintf("providers: upstream status %d", e.Status)
	// Only identifiers are safe to print.
	for _, v := range []string{e.Type, e.Code} {
		if identifier.MatchString(v) {
			out += " " + v
		}
	}
	return out
}

// UnsupportedError reports a request that a provider kind cannot express. The
// reason is fixed text without request content.
type UnsupportedError struct{ Reason string }

// Error implements error.
func (e *UnsupportedError) Error() string { return "providers: " + e.Reason }

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_.]{0,63}$`)

// ErrInvalidResponse stands for decoder errors, whose messages can quote the
// response.
var ErrInvalidResponse = errors.New("providers: invalid response from provider")

// NewHTTPClient returns the client for provider calls. It does not follow
// redirects, which could resend a prompt to another host. Deadlines come from
// the request context.
func NewHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 100
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
