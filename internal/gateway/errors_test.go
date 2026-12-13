package gateway

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/weirhq/weir/internal/modules/catalog/providers"
)

func TestUnsupportedRequestIsAClientError(t *testing.T) {
	got := toClient(fmt.Errorf("chat: %w", &providers.UnsupportedError{Reason: "this provider has no embeddings"}))
	if got.Status != http.StatusBadRequest || got.Code != "invalid_request" || got.Message != "this provider has no embeddings" {
		t.Errorf("%+v", got)
	}
}
