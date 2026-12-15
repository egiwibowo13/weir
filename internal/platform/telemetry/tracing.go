package telemetry

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// EndpointEnv is the standard OpenTelemetry variable. Tracing is on only when it is set.
const EndpointEnv = "OTEL_EXPORTER_OTLP_ENDPOINT"

const tracerName = "weir"

// Tracer creates request spans. The zero value is not usable, use NewTracer.
type Tracer struct {
	tracer trace.Tracer
}

// NewTracer returns a Tracer on the given provider.
func NewTracer(tp trace.TracerProvider) *Tracer {
	return &Tracer{tracer: tp.Tracer(tracerName)}
}

// Noop returns a Tracer that records nothing.
func Noop() *Tracer { return NewTracer(noop.NewTracerProvider()) }

// SetupTracing returns a Tracer that exports over OTLP HTTP when OTEL_EXPORTER_OTLP_ENDPOINT
// is set, and a no op Tracer otherwise. shutdown flushes pending spans.
func SetupTracing(ctx context.Context) (*Tracer, func(context.Context) error, error) {
	if os.Getenv(EndpointEnv) == "" {
		return Noop(), func(context.Context) error { return nil }, nil
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("create trace exporter: %w", err)
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter))
	return NewTracer(tp), tp.Shutdown, nil
}

// RequestSpan is what a span may carry. It has no field for content, so none can be added.
type RequestSpan struct {
	Route    string
	Provider string
	Decision string
	Duration time.Duration
}

// RecordRequest emits one finished span with the route, provider, decision and duration.
func (t *Tracer) RecordRequest(ctx context.Context, s RequestSpan) {
	end := time.Now()
	_, span := t.tracer.Start(ctx, "gateway.request", trace.WithTimestamp(end.Add(-s.Duration)))
	span.SetAttributes(
		attribute.String("weir.route", s.Route),
		attribute.String("weir.provider", s.Provider),
		attribute.String("weir.decision", s.Decision),
		attribute.Int64("weir.duration_ms", s.Duration.Milliseconds()),
	)
	span.End(trace.WithTimestamp(end))
}
