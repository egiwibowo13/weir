package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
)

// A caller cannot get tokens back by leaving, or by not asking for usage.
func TestSettleTokens(t *testing.T) {
	text := "delapan." // two tokens
	for name, tt := range map[string]struct {
		ex   exchange
		want int
	}{
		"usage reported":       {exchange{sent: true, usage: &providers.Usage{PromptTokens: 7, CompletionTokens: 5}}, 12},
		"blocked before sent":  {exchange{status: http.StatusForbidden}, 0},
		"provider turned away": {exchange{sent: true, refused: true}, 0},
		"caller left":          {exchange{sent: true, status: statusClientClosed, output: 8}, 82},
		"provider timed out":   {exchange{sent: true, status: http.StatusBadGateway}, 80},
		"answer without usage": {exchange{sent: true, status: http.StatusOK, output: 9}, 83},
	} {
		got := -1
		ex := tt.ex
		ex.estimated, ex.settle = 80, func(_ context.Context, actual int) { got = actual }
		ex.req = httptest.NewRequest(http.MethodPost, "/", nil)
		ex.settleTokens()
		if got != tt.want {
			t.Errorf("%s: %d, want %d", name, got, tt.want)
		}
	}

	var ex exchange
	ex.sawOutput(providers.Message{Content: providers.Content{Text: &text}, Refusal: &text})
	ex.sawDelta(providers.Delta{Content: &text, ToolCalls: []providers.ToolCall{{Function: providers.FunctionCall{Arguments: text}}}})
	if ex.output != 4*len(text) {
		t.Errorf("output %d", ex.output)
	}
}
