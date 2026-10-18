package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/ratelimit"
)

const (
	incomingTrace = "4bf92f3577b34da6a3ce929d0e0e4736"
	sampledParent = "00-" + incomingTrace + "-00f067aa0ba902b7-01"
	droppedParent = "00-" + incomingTrace + "-00f067aa0ba902b7-00"
)

// traced builds a pipeline whose spans land in the returned recorder, sampling new traces at ratio.
func traced(t *testing.T, ratio float64, opts Options, routes ...catalog.Route) (http.Handler, *tracetest.SpanRecorder, func() string) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	tp := obs.NewTracerProvider(ratio, sdktrace.WithSpanProcessor(rec))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	opts.Tracing = tp
	h, logs := newHandlerOpts(t, opts, routes...)
	return h, rec, logs.String
}

// traceUpstream records the traceparent it receives.
func traceUpstream(t *testing.T, status int) (string, *[]string) {
	t.Helper()
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("traceparent"))
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &got
}

func withTraceparent(tp string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("traceparent", tp) }
}

func TestCA_31_1_NoEndpointNoTraces(t *testing.T) {
	tp, _, err := obs.NewTracing(context.Background(), "", 1)
	if err != nil {
		t.Fatal(err)
	}
	url, got := traceUpstream(t, 200)
	h, logs := newHandlerOpts(t, Options{Tracing: tp}, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	do(h, "GET", "/x")
	do(h, "GET", "/x", withTraceparent(sampledParent))
	// Nothing is generated: a new request carries no traceparent, and a caller's one passes as it came.
	if len(*got) != 2 || (*got)[0] != "" || (*got)[1] != sampledParent {
		t.Errorf("upstream traceparents = %q", *got)
	}
	if strings.Contains(logs.String(), "trace_id") {
		t.Errorf("trace_id without traces: %s", logs)
	}
}

func TestCA_31_2_SamplingRespectsTheCaller(t *testing.T) {
	url, _ := traceUpstream(t, 200)
	route := catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url}
	cases := []struct {
		name        string
		ratio       float64
		traceparent string
		wantSpans   bool
	}{
		{"ratio 1, new trace", 1, "", true},
		{"ratio 0, new trace", 0, "", false},
		{"ratio 0, sampled caller", 0, sampledParent, true},
		{"ratio 1, caller that dropped it", 1, droppedParent, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, rec, _ := traced(t, c.ratio, Options{}, route)
			for range 20 {
				var mutate []func(*http.Request)
				if c.traceparent != "" {
					mutate = append(mutate, withTraceparent(c.traceparent))
				}
				do(h, "GET", "/x", mutate...)
			}
			spans := rec.Ended()
			if c.wantSpans != (len(spans) > 0) || (c.wantSpans && len(spans) != 40) { // root + attempt per request
				t.Fatalf("%d spans", len(spans))
			}
			for _, s := range spans {
				if c.traceparent != "" && s.SpanContext().TraceID().String() != incomingTrace {
					t.Errorf("span %s left the caller's trace: %s", s.Name(), s.SpanContext().TraceID())
				}
			}
		})
	}
}

func attr(s sdktrace.ReadOnlySpan, key string) attribute.Value {
	for _, kv := range s.Attributes() {
		if string(kv.Key) == key {
			return kv.Value
		}
	}
	return attribute.Value{}
}

func TestCA_31_3_SpansOfASampledRequest(t *testing.T) {
	// The first instance fails (503) and the retry goes to the second one.
	bad, _ := traceUpstream(t, http.StatusServiceUnavailable)
	good, _ := traceUpstream(t, http.StatusOK)
	reg := auth.NewRegistry()
	reg.Register("test", userHeader{})
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	h, rec, _ := traced(t, 1, Options{Auth: reg, RateLimiter: ratelimit.New(rdb)},
		catalog.Route{ID: "a", ServiceName: "orders", PathPattern: "/", UpstreamURLs: []string{bad, good}, AuthType: "test", RateLimitRPM: 10, RetryCount: 1})
	if w := do(h, "GET", "/x", func(r *http.Request) { r.Header.Set("X-Test-User", "u1") }); w.Code != 200 {
		t.Fatalf("status %d", w.Code)
	}

	spans := rec.Ended()
	var root sdktrace.ReadOnlySpan
	byName := map[string][]sdktrace.ReadOnlySpan{}
	for _, s := range spans {
		byName[s.Name()] = append(byName[s.Name()], s)
		if !s.Parent().IsValid() {
			root = s
		}
	}
	if root == nil || root.SpanKind() != trace.SpanKindServer || attr(root, "http.response.status_code").AsInt64() != 200 ||
		attr(root, "gateway.service").AsString() != "orders" {
		t.Fatalf("root span: %+v", root)
	}
	if len(byName["auth"]) != 1 || len(byName["ratelimit"]) != 1 || len(byName["upstream"]) != 2 {
		t.Fatalf("spans: %v", names(spans))
	}
	for i, want := range []struct {
		instance string
		status   int64
	}{{bad, 503}, {good, 200}} {
		s := byName["upstream"][i]
		if s.SpanKind() != trace.SpanKindClient || attr(s, "gateway.instance").AsString() != want.instance ||
			attr(s, "http.response.status_code").AsInt64() != want.status {
			t.Errorf("attempt %d: kind %v attrs %v", i, s.SpanKind(), s.Attributes())
		}
	}
	for _, s := range spans {
		if s.SpanContext().TraceID() != root.SpanContext().TraceID() || (s != root && s.Parent().SpanID() != root.SpanContext().SpanID()) {
			t.Errorf("span %s is not a child of the root", s.Name())
		}
	}
}

func names(spans []sdktrace.ReadOnlySpan) []string {
	out := make([]string, len(spans))
	for i, s := range spans {
		out[i] = s.Name()
	}
	return out
}

func TestCA_31_4_TraceparentToUpstreamAndTraceIDInLog(t *testing.T) {
	url, got := traceUpstream(t, 200)
	h, rec, logs := traced(t, 1, Options{}, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	do(h, "GET", "/x", withTraceparent(sampledParent))

	var attempt sdktrace.ReadOnlySpan
	for _, s := range rec.Ended() {
		if s.Name() == "upstream" {
			attempt = s
		}
	}
	if attempt == nil {
		t.Fatal("no attempt span")
	}
	want := "00-" + incomingTrace + "-" + attempt.SpanContext().SpanID().String() + "-01"
	if len(*got) != 1 || (*got)[0] != want {
		t.Errorf("upstream traceparent = %q, want %q", *got, want)
	}
	if !strings.Contains(logs(), `"trace_id":"`+incomingTrace+`"`) {
		t.Errorf("log without trace_id: %s", logs())
	}

	// A new trace that is not sampled still sends a traceparent, so the upstream can join the same id.
	url2, got2 := traceUpstream(t, 200)
	h, _, logs = traced(t, 0, Options{}, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url2})
	do(h, "GET", "/x")
	if len(*got2) != 1 || !strings.HasPrefix((*got2)[0], "00-") || !strings.HasSuffix((*got2)[0], "-00") {
		t.Errorf("unsampled traceparent = %q", *got2)
	}
	if strings.Contains(logs(), "trace_id") {
		t.Errorf("trace_id of a trace nobody records: %s", logs())
	}
}
