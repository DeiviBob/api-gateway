package gateway

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// stateKey holds the *reqState that later stages fill for the logging stage.
type stateKey struct{}

// reqState is what the inner stages report back to logging once the request is done.
type reqState struct {
	service string // set by RouteMatch; "" = no route
}

// logging sets the request id, writes one line per request (CA-28.4) and counts it once in
// gateway_requests_total (RNF-12). The full line of CA-28.1 (upstream, user, trace, level by status) arrives in T-45.
func logging(log *slog.Logger, metrics *obs.Metrics, hijacked *Hijacked, next http.Handler) http.Handler {
	return httpx.WithRequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK, hijacked: hijacked}
		st := &reqState{}
		next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), stateKey{}, st)))
		metrics.ObserveRequest(st.service, r.Method, sw.status, time.Since(start))
		log.Info("request",
			"request_id", httpx.RequestID(r.Context()),
			"method", r.Method,
			"path", r.URL.Path, // never the query: it may carry an api_key (CA-28.2)
			"status", sw.status,
			"latency_ms", time.Since(start).Milliseconds(),
		)
	}))
}

// statusWriter records the status and keeps Flush and Hijack reachable, both as methods
// (for type assertions) and through Unwrap (for http.ResponseController), so streaming
// and WebSocket keep working behind it.
type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	hijacked    *Hijacked // nil = not tracked
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader && code >= http.StatusOK { // 1xx are informational, the final status comes later
		w.status, w.wroteHeader = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) Flush() {
	w.wroteHeader = true
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.status = http.StatusSwitchingProtocols
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil && w.hijacked != nil {
		conn = w.hijacked.track(conn)
	}
	return conn, rw, err
}
