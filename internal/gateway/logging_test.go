package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
)

// requestLines returns the `request` lines of a JSON log.
func requestLines(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var line map[string]any
		if err := json.Unmarshal([]byte(l), &line); err != nil {
			t.Fatalf("not JSON: %q", l)
		}
		if line["msg"] == "request" {
			out = append(out, line)
		}
	}
	return out
}

// oneRequestLine fails unless the log has exactly one `request` line (RNF-12).
func oneRequestLine(t *testing.T, logs *bytes.Buffer) map[string]any {
	t.Helper()
	lines := requestLines(t, logs)
	if len(lines) != 1 {
		t.Fatalf("%d request lines: %s", len(lines), logs)
	}
	return lines[0]
}

func TestCA_28_1_RequestLineHasEveryField(t *testing.T) {
	url, _ := upstream(t)
	reg := auth.NewRegistry()
	reg.Register("test", userHeader{})
	h, logs := newHandlerOpts(t, Options{Auth: reg},
		catalog.Route{ID: "a", ServiceName: "orders", PathPattern: "/orders", UpstreamURL: url, AuthType: "test"})
	do(h, "POST", "/orders/1", func(r *http.Request) {
		r.Header.Set("X-Test-User", "user-7")
		r.Header.Set("X-Request-ID", "req-1")
	})
	line := oneRequestLine(t, logs)
	want := map[string]any{
		"level": "WARN", "msg": "request", "request_id": "req-1", "method": "POST", "path": "/orders/1",
		"status": float64(418), "service": "orders", "upstream": url, "user_id": "user-7",
	}
	for k, v := range want {
		if line[k] != v {
			t.Errorf("%s = %v, want %v (line %v)", k, line[k], v, line)
		}
	}
	if _, ok := line["latency_ms"].(float64); !ok {
		t.Errorf("latency_ms missing: %v", line)
	}
	if _, ok := line["trace_id"]; ok {
		t.Errorf("trace_id without a trace: %v", line)
	}
}

func TestCA_28_1_FieldsOnlyWhenKnown(t *testing.T) {
	url, _ := upstream(t)
	reg := auth.NewRegistry()
	reg.Register("test", userHeader{})
	h, logs := newHandlerOpts(t, Options{Auth: reg},
		catalog.Route{ID: "a", ServiceName: "orders", PathPattern: "/orders", UpstreamURL: url, AuthType: "test"})

	do(h, "GET", "/nothing") // no route
	if line := oneRequestLine(t, logs); line["service"] != nil || line["upstream"] != nil || line["user_id"] != nil || line["status"] != float64(404) {
		t.Errorf("no route: %v", line)
	}
	logs.Reset()
	do(h, "GET", "/orders") // route, but rejected by auth before any upstream
	if line := oneRequestLine(t, logs); line["service"] != "orders" || line["upstream"] != nil || line["user_id"] != nil || line["status"] != float64(401) {
		t.Errorf("rejected: %v", line)
	}
}

func TestCA_28_2_NoQueryNorKeyInLogs(t *testing.T) {
	url, _ := upstream(t)
	h, logs := newHandlerOpts(t, Options{}, catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: url})
	do(h, "GET", "/x?api_key=gw_supersecret&b=2")
	if line := oneRequestLine(t, logs); line["path"] != "/x" {
		t.Errorf("path = %v", line["path"])
	}
	if strings.Contains(logs.String(), "supersecret") || strings.Contains(logs.String(), "b=2") {
		t.Errorf("query in the log: %s", logs)
	}
}

func TestCA_28_3_LevelByStatus(t *testing.T) {
	for status, level := range map[int]string{200: "INFO", 302: "INFO", 399: "INFO", 400: "WARN", 404: "WARN", 429: "WARN", 500: "ERROR", 501: "ERROR"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		r := catalog.Route{ID: "a", PathPattern: "/", UpstreamURL: srv.URL, RetryCount: 0}
		h, logs := newHandlerOpts(t, Options{}, r)
		do(h, "GET", "/x")
		if line := oneRequestLine(t, logs); line["level"] != level || line["status"] != float64(status) {
			t.Errorf("status %d: %v", status, line)
		}
		srv.Close()
	}
}

// CA-28.5 (streaming part): the flushes reach the client while the upstream is still writing, and
// the log keeps the status of the stream.
func TestCA_28_5_StreamingFlushesAndLogsItsStatus(t *testing.T) {
	release := make(chan struct{})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, "first\n")
		w.(http.Flusher).Flush()
		<-release
		_, _ = io.WriteString(w, "second\n")
	}))
	t.Cleanup(up.Close)
	t.Cleanup(func() { close(release) }) // before up.Close, in case the test fails early
	h, logs := newHandlerOpts(t, Options{}, catalog.Route{ID: "a", ServiceName: "events", PathPattern: "/", UpstreamURL: up.URL})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	req, _ := http.NewRequestWithContext(context.Background(), "GET", srv.URL+"/stream", nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	br := bufio.NewReader(resp.Body)
	if first, err := br.ReadString('\n'); err != nil || first != "first\n" {
		t.Fatalf("first chunk before the end of the stream: %q %v", first, err)
	}
	release <- struct{}{}
	if rest, _ := io.ReadAll(br); string(rest) != "second\n" {
		t.Fatalf("rest = %q", rest)
	}
	_ = resp.Body.Close()
	srv.Close() // waits for the handler, so its line is written and logs is safe to read
	if !strings.Contains(logs.String(), `"msg":"request"`) || !strings.Contains(logs.String(), `"status":207`) {
		t.Errorf("log: %s", logs)
	}
}
