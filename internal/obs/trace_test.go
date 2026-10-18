package obs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCA_31_1_NoEndpointMakesNoSpans(t *testing.T) {
	tp, shutdown, err := NewTracing(context.Background(), "", 1)
	if err != nil {
		t.Fatal(err)
	}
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

// NewTracing sends the spans by OTLP/HTTP to <endpoint>/v1/traces.
func TestCA_31_2_ExportsOverOTLPHTTP(t *testing.T) {
	paths := make(chan string, 4)
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		paths <- r.Method + " " + r.URL.Path + " " + r.Header.Get("Content-Type")
	}))
	defer collector.Close()
	tp, shutdown, err := NewTracing(context.Background(), collector.URL+"/", 1)
	if err != nil {
		t.Fatal(err)
	}
	_, span := tp.Tracer("t").Start(context.Background(), "x")
	span.End()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-paths:
		if p != "POST /v1/traces application/x-protobuf" {
			t.Errorf("collector got %q", p)
		}
	default:
		t.Fatal("nothing exported")
	}
}
