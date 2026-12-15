package telemetry

import (
	"context"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestRecordRequestAttributes(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	tr := NewTracer(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	tr.RecordRequest(context.Background(), RequestSpan{Route: "chat_default", Provider: "openai", Decision: "masked", Duration: 120 * time.Millisecond})

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("spans = %d, want 1", len(spans))
	}
	allowed := map[string]bool{"weir.route": true, "weir.provider": true, "weir.decision": true, "weir.duration_ms": true}
	attrs := spans[0].Attributes()
	if len(attrs) != len(allowed) {
		t.Fatalf("attributes = %d, want %d", len(attrs), len(allowed))
	}
	for _, a := range attrs {
		if !allowed[string(a.Key)] {
			t.Errorf("unexpected attribute %q", a.Key)
		}
	}
	if len(spans[0].Events()) != 0 {
		t.Error("span has events")
	}
}

func TestSetupTracingNoopWithoutEndpoint(t *testing.T) {
	t.Setenv(EndpointEnv, "")
	tr, shutdown, err := SetupTracing(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	tr.RecordRequest(context.Background(), RequestSpan{Route: "r"})
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if tr.tracer == nil {
		t.Fatal("tracer is nil")
	}
}

func TestSetupTracingEnabledWithEndpoint(t *testing.T) {
	t.Setenv(EndpointEnv, "http://127.0.0.1:1")
	tr, shutdown, err := SetupTracing(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if tr == nil || shutdown == nil {
		t.Fatal("expected tracer and shutdown")
	}
}
