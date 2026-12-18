package gateway

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
)

func TestUnsupportedRequestIsAClientError(t *testing.T) {
	got := toClient(fmt.Errorf("chat: %w", &providers.UnsupportedError{Reason: "this provider has no embeddings"}))
	if got.Status != http.StatusBadRequest || got.Code != "invalid_request" || got.Message != "this provider has no embeddings" {
		t.Errorf("%+v", got)
	}
}

// call returns the error of a real request, wrapped as the catalog does.
func call(t *testing.T, client *http.Client, url string) error {
	t.Helper()
	res, err := client.Post(url, "application/json", nil)
	if err == nil {
		_ = res.Body.Close()
		t.Fatalf("%s: no error", url)
	}
	return fmt.Errorf("catalog: chat: %w", fmt.Errorf("providers: call provider: %w", err))
}

func TestUncounted(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedURL := "http://" + closed.Addr().String()
	_ = closed.Close()

	untrusted := httptest.NewUnstartedServer(http.NotFoundHandler())
	untrusted.Config.ErrorLog = log.New(io.Discard, "", 0) // the handshake fails on purpose
	untrusted.StartTLS()
	t.Cleanup(untrusted.Close)

	// A provider that reads the request and then drops the connection.
	dropping, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dropping.Close() })
	go func() {
		for {
			conn, err := dropping.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Read(make([]byte, 4096))
			_ = conn.Close()
		}
	}()

	client := &http.Client{}
	for name, tt := range map[string]struct {
		err  error
		want bool
	}{
		"connection refused": {call(t, client, closedURL), true},
		"no such host":       {fmt.Errorf("catalog: %w", &net.DNSError{Err: "no such host", Name: "provider.invalid", IsNotFound: true}), true},
		"untrusted tls":      {call(t, client, untrusted.URL), true},
		"server error":       {fmt.Errorf("catalog: %w", &providers.UpstreamError{Status: 503}), true},
		"wrong credential":   {fmt.Errorf("catalog: %w", &providers.UpstreamError{Status: 401}), true},
		"rejected":           {fmt.Errorf("catalog: %w", &providers.UpstreamError{Status: 400}), true},
		"dropped after sent": {call(t, client, "http://"+dropping.Addr().String()), false},
		"timed out":          {fmt.Errorf("%w: %w", catalog.ErrUpstreamTimeout, io.ErrUnexpectedEOF), false},
		"broken answer":      {fmt.Errorf("catalog: %w", providers.ErrInvalidResponse), false},
	} {
		if got := uncounted(tt.err); got != tt.want {
			t.Errorf("%s: %v, want %v (%v)", name, got, tt.want, tt.err)
		}
	}
}
