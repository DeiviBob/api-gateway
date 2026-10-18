package obs

import (
	"context"
	"fmt"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// Propagator reads and writes the W3C traceparent header (CA-31.2, CA-31.4).
var Propagator = propagation.TraceContext{}

// serviceName names the gateway in the traces.
const serviceName = "api-gateway"

// Sampler respects the caller's decision when a traceparent comes in and samples new traces at ratio
// (CA-31.2): 1 keeps all, 0 none.
func Sampler(ratio float64) sdktrace.Sampler {
	return sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))
}

// NewTracing exports spans over OTLP/HTTP to endpoint (OTEL_EXPORTER_OTLP_ENDPOINT, a base URL to which
// the traces path is added, as the variable means in OpenTelemetry). An empty endpoint means no traces at
// all: a no-op provider that neither records nor exports (CA-31.1). shutdown flushes what is pending.
func NewTracing(ctx context.Context, endpoint string, ratio float64) (tp trace.TracerProvider, shutdown func(context.Context) error, err error) {
	if endpoint == "" {
		return noop.NewTracerProvider(), func(context.Context) error { return nil }, nil
	}
	// New does not connect; spans are sent in batches in the background.
	exp, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(strings.TrimSuffix(endpoint, "/")+"/v1/traces"))
	if err != nil {
		return nil, nil, fmt.Errorf("obs: otlp exporter: %w", err)
	}
	sdk := NewTracerProvider(ratio, sdktrace.WithBatcher(exp))
	return sdk, sdk.Shutdown, nil
}

// NewTracerProvider is the SDK provider with the gateway's sampler; tests pass an in-memory processor.
func NewTracerProvider(ratio float64, opts ...sdktrace.TracerProviderOption) *sdktrace.TracerProvider {
	return sdktrace.NewTracerProvider(append([]sdktrace.TracerProviderOption{
		sdktrace.WithSampler(Sampler(ratio)),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", serviceName))),
	}, opts...)...)
}
