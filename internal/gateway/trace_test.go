package gateway

import (
	"net/http"
	"net/http/httptest"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/platform/telemetry"
)

func finish(t *testing.T, g *Gateway) {
	t.Helper()
	ex := &exchange{
		principal: apps.Principal{Mode: "monitor"},
		req:       httptest.NewRequest(http.MethodPost, "/", nil),
		target:    &catalog.Target{Name: "chat", Primary: catalog.ModelTarget{ProviderSlug: "acme"}},
		status:    http.StatusOK, decision: "allowed",
	}
	done, ok := g.begin(httptest.NewRecorder(), ex)
	if !ok {
		t.Fatal("begin refused")
	}
	done()
}

// A finished request is one span with the four allowed attributes and nothing else.
func TestRequestEmitsOneSpanWithFourAttributes(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	g := New(Deps{Tracer: telemetry.NewTracer(tp)})

	finish(t, g)

	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("%d spans", len(spans))
	}
	want := map[string]string{"weir.route": "chat", "weir.provider": "acme", "weir.decision": "allowed"}
	attrs := spans[0].Attributes
	if len(attrs) != 4 {
		t.Fatalf("%d attributes: %v", len(attrs), attrs)
	}
	for _, a := range attrs {
		key := string(a.Key)
		if key == "weir.duration_ms" {
			continue
		}
		if w, ok := want[key]; !ok || a.Value.AsString() != w {
			t.Errorf("unexpected attribute %s=%v", key, a.Value.String())
		}
	}
}

// Without a tracer nothing is recorded and nothing fails.
func TestNoTracerRecordsNothing(t *testing.T) {
	finish(t, New(Deps{}))
}
