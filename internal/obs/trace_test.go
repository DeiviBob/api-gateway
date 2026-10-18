package obs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestCA_31_1_NoEndpointMakesNoSpans(t *testing.T) {
	tp, shutdown := NewTracing("", 1)
	defer func() { _ = shutdown(context.Background()) }()
	if _, span := tp.Tracer("t").Start(context.Background(), "x"); span.IsRecording() || span.SpanContext().IsValid() {
		t.Fatal("the provider without endpoint makes spans")
	}
}

// The sampler in production is the same one (ParentBased over TraceIDRatioBased).
func TestCA_31_2_RatioSamplesAShare(t *testing.T) {
	tp := NewTracerProvider(0.5)
	sampled := 0
	for range 2000 {
		if _, s := tp.Tracer("t").Start(context.Background(), "x"); s.SpanContext().IsSampled() {
			sampled++
		}
	}
	if sampled < 850 || sampled > 1150 {
		t.Errorf("sampled %d of 2000 at 0.5", sampled)
	}
}

// NewTracing sends the spans by OTLP/HTTP, JSON encoding, to <endpoint>/v1/traces.
func TestCA_31_2_ExportsOverOTLPHTTP(t *testing.T) {
	type request struct {
		line string
		body []byte
	}
	got := make(chan request, 4)
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- request{r.Method + " " + r.URL.Path + " " + r.Header.Get("Content-Type"), b}
	}))
	defer collector.Close()
	tp, shutdown := NewTracing(collector.URL+"/", 1)
	ctx, root := tp.Tracer("gw").Start(context.Background(), "GET", trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attribute.Int("http.response.status_code", 502), attribute.String("gateway.service", "orders"),
			attribute.Bool("ok", false), attribute.Float64("ratio", 0.5)))
	_, child := tp.Tracer("gw").Start(ctx, "upstream", trace.WithSpanKind(trace.SpanKindClient))
	child.RecordError(errors.New("refused"))
	child.SetStatus(codes.Error, "refused")
	child.End()
	root.End()
	flush, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := shutdown(flush); err != nil {
		t.Fatal(err)
	}
	var req request
	select {
	case req = <-got:
	default:
		t.Fatal("nothing exported")
	}
	if req.line != "POST /v1/traces application/json" {
		t.Errorf("collector got %q", req.line)
	}

	tid := root.SpanContext().TraceID().String()
	want := map[string]any{"resourceSpans": []any{map[string]any{
		"resource": map[string]any{"attributes": []any{kv("service.name", "stringValue", "api-gateway")}},
		"scopeSpans": []any{map[string]any{"scope": map[string]any{"name": "gw"}, "spans": []any{
			map[string]any{
				"traceId": tid, "spanId": child.SpanContext().SpanID().String(), "parentSpanId": root.SpanContext().SpanID().String(),
				"name": "upstream", "kind": 3.0, "status": map[string]any{"code": 2.0, "message": "refused"},
				"events": []any{map[string]any{"name": "exception"}},
			},
			map[string]any{
				"traceId": tid, "spanId": root.SpanContext().SpanID().String(), "name": "GET", "kind": 2.0,
				"status": map[string]any{"code": 0.0},
				"attributes": []any{
					kv("http.response.status_code", "intValue", "502"), kv("gateway.service", "stringValue", "orders"),
					kv("ok", "boolValue", false), kv("ratio", "doubleValue", 0.5),
				},
			},
		}}},
	}}}
	var body map[string]any
	if err := json.Unmarshal(req.body, &body); err != nil {
		t.Fatal(err)
	}
	// Times and the exception's attributes vary: check they are there, then compare the rest.
	for _, raw := range body["resourceSpans"].([]any)[0].(map[string]any)["scopeSpans"].([]any)[0].(map[string]any)["spans"].([]any) {
		span := raw.(map[string]any)
		for _, k := range []string{"startTimeUnixNano", "endTimeUnixNano"} {
			if _, err := strconv.ParseInt(span[k].(string), 10, 64); err != nil {
				t.Errorf("%s = %v", k, span[k])
			}
			delete(span, k)
		}
		events, _ := span["events"].([]any)
		for _, ev := range events {
			delete(ev.(map[string]any), "timeUnixNano")
			delete(ev.(map[string]any), "attributes")
		}
	}
	if diff := cmp.Diff(want, body); diff != "" {
		t.Errorf("OTLP body (-want +got):\n%s", diff)
	}
}

func kv(key, typ string, v any) map[string]any {
	return map[string]any{"key": key, "value": map[string]any{typ: v}}
}

// A collector that answers an error is reported, not ignored.
func TestOTLPExporterReportsCollectorErrors(t *testing.T) {
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer collector.Close()
	tp := NewTracerProvider(1)
	_, span := tp.Tracer("t").Start(context.Background(), "x")
	span.End()
	exp := newOTLPExporter(collector.URL + "/v1/traces")
	if err := exp.ExportSpans(context.Background(), []sdktrace.ReadOnlySpan{span.(sdktrace.ReadOnlySpan)}); err == nil {
		t.Error("503 from the collector reported as success")
	}
}
