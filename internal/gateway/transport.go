package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/http/httputil"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

// defaultAttemptTimeout applies when the route's timeout_ms is ≤ 0 (CA-13.7).
const defaultAttemptTimeout = 5 * time.Second

// retryBodyMaxBytes is the largest body kept in memory to be resent (D-23).
const retryBodyMaxBytes = 1 << 20

// firstBackoff doubles on each retry: 50 ms, 100 ms, 200 ms… (fuente §7.2).
const firstBackoff = 50 * time.Millisecond

// What ErrorHandler turns into 504 `gateway timeout`, 503 `service unavailable` and 502 `upstream unavailable`.
var (
	errDeadline    = errors.New("request deadline exceeded")
	errCircuitOpen = errors.New("circuit open")
	errExhausted   = errors.New("upstream attempts exhausted")
	errLocal       = errors.New("request refused before connecting") // by net/http itself (B-42)
	errConnect     = errors.New("connect timeout")                   // timeout_ms ran out before a connection (B-43)
)

// What ErrorHandler turns into 400 `invalid request body` and 408 `request timeout`: the client's body
// failed or stalled, which says nothing about the upstream (B-27).
var (
	errClientBody     = errors.New("client body")
	errClientBodySlow = errors.New("client body too slow")
)

// transport is the proxy's RoundTripper: each attempt picks an instance, has its own timeout and
// reports to the passive ejection; failed attempts are retried within the request deadline (HU-13).
type transport struct {
	inner    http.RoundTripper
	bal      *balancer
	ejector  *resilience.Ejector
	budgets  *resilience.Budgets
	breakers *resilience.Breakers
	deadline time.Duration // REQUEST_DEADLINE_MS, from the request's arrival (CA-13.6)
	metrics  *obs.Metrics
	now      func() time.Time
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Context().Value(matchKey{}).(match).route
	// The breaker decides before the body is touched (D-26): without a slot, 503 at once and the upstream
	// is not called (T6, T9). Any request may probe, whatever its body (T7, T8).
	probe, done, err := t.breakers.Allow(r.ServiceID, resilience.BreakerParams{
		MaxFailures: r.CBMaxFailures, Cooldown: time.Duration(r.CBCooldownSeconds) * time.Second,
	})
	if err != nil {
		t.metrics.UpstreamError(r.ServiceName, obs.ReasonCircuitOpen)
		return nil, errCircuitOpen
	}
	if req.Body != nil && req.Body != http.NoBody {
		req.Body = &clientBody{ReadCloser: req.Body}
	}
	if isWebSocket(req) {
		return t.webSocket(req, r, done)
	}
	// The pipeline spent the deadline: no attempt, and no result, since the upstream was not called
	// (CA-13.6, C-12). Checked here because the timer below would fire in another goroutine.
	if t.remaining(req) <= 0 {
		done(resilience.Abandoned)
		t.metrics.UpstreamError(r.ServiceName, obs.ReasonDeadline)
		return nil, errDeadline
	}
	t.budgets.Request(r.ServiceID)
	// The deadline checks the client's body before it cancels, which a context's own timer cannot.
	ctx, cancel := context.WithCancelCause(req.Context())
	deadline := time.AfterFunc(t.remaining(req), func() { stall(req); cancel(context.DeadlineExceeded) })
	stop := func() { deadline.Stop(); cancel(nil) }
	resp, err := t.attempts(req.WithContext(ctx), r, probe)
	done(outcome(req, resp, err))
	if err != nil {
		stop()
		return nil, err
	}
	resp.Body = &cancelBody{resp.Body, stop} // the deadline also covers reading the body
	return resp, nil
}

// remaining is what is left of REQUEST_DEADLINE_MS, which runs from the request's arrival and covers
// reading its body (CA-13.6, C-10).
func (t *transport) remaining(req *http.Request) time.Duration {
	if arrived := stateOf(req.Context()).arrived; !arrived.IsZero() {
		return t.deadline - t.now().Sub(arrived)
	}
	return t.deadline // the transport tested alone
}

// attempts runs up to retry_count + 1 attempts. Only a body that is known and ≤ 1 MB is kept and
// resent; any other body streams in a single attempt (CA-13.9, CA-13.10). A probe has a single attempt
// whatever its body, which then streams too (RN-10, C-10).
func (t *transport) attempts(req *http.Request, r *routing.Route, probe bool) (*http.Response, error) {
	total := r.RetryCount + 1
	if probe {
		total = 1
	}
	var body []byte
	switch {
	case req.Body == nil || req.Body == http.NoBody:
	case total > 1 && req.ContentLength > 0 && req.ContentLength <= retryBodyMaxBytes:
		var err error
		body, err = io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errClientBody, err)
		}
		if err := clientBodyErr(req); err != nil { // the deadline ran out while it trickled in: 408, not 504 (H-66)
			return nil, err
		}
	default:
		total = 1
	}
	var failed string
	// deadline is the error once the deadline ran out: a failure for the breaker only after an attempt of
	// this request failed by the upstream (C-12).
	deadline := func(afterFailure bool) error {
		t.metrics.UpstreamError(r.ServiceName, obs.ReasonDeadline)
		if afterFailure {
			return fmt.Errorf("%w: %w", errDeadline, errExhausted)
		}
		return errDeadline
	}
	for i := 0; ; i++ {
		if t.deadlineHit(req) { // no time left: no new attempt (CA-13.6)
			return nil, deadline(i > 0)
		}
		if i > 0 && t.breakers.State(r.ServiceID) == resilience.Open { // another request opened it meanwhile
			t.metrics.UpstreamError(r.ServiceName, obs.ReasonCircuitOpen)
			return nil, errCircuitOpen
		}
		inst := t.bal.pick(r, failed)
		var sent atomic.Bool
		ar := req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
			WroteHeaders: func() { sent.Store(true) },
		}))
		if body != nil {
			ar.Body = io.NopCloser(bytes.NewReader(body))
			ar.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
		}
		resp, err := t.attempt(ar, r, inst)
		switch {
		case errors.Is(err, errLocal): // another attempt would be refused the same way
			return nil, err
		case clientBodyErr(req) != nil: // over MAX_BODY_BYTES, cut or too slow: the client's fault (B-23)
			closeBody(resp)
			return nil, clientBodyErr(req)
		case t.deadlineHit(req):
			closeBody(resp)
			return nil, deadline(i > 0)
		case req.Context().Err() != nil: // the client went away
			closeBody(resp)
			return nil, req.Context().Err()
		}
		if reason := failReason(resp, err); reason != "" {
			t.metrics.UpstreamError(r.ServiceName, reason)
		}
		switch {
		case err == nil && !retryStatus(resp.StatusCode):
			return resp, nil // CA-13.2
		case i == total-1 || (sent.Load() && !idempotent(req.Method)): // CA-13.5, CA-13.3
			closeBody(resp)
			return nil, fmt.Errorf("%w: %w", errExhausted, attemptErr(resp, err))
		case !t.budgets.TryRetry(r.ServiceID): // CA-13.8: the first result as it came
			return resp, err
		}
		closeBody(resp)
		if !sleep(req.Context(), firstBackoff<<i) {
			if t.deadlineHit(req) {
				return nil, deadline(true)
			}
			return nil, req.Context().Err()
		}
		t.metrics.Retry(r.ServiceName)
		failed = inst
	}
}

// outcome is the request's result for the breaker (RN-11): only what the upstream is to blame for fails
// (a final 5xx, a connection error, no headers within timeout_ms); any answer below 500 succeeds; a client
// that went away or failed to send its body, or a deadline before any attempt failed, counts neither way.
func outcome(req *http.Request, resp *http.Response, err error) resilience.Outcome {
	switch {
	case req.Context().Err() != nil || clientBodyErr(req) != nil:
		return resilience.Abandoned
	case errors.Is(err, errDeadline) && !errors.Is(err, errExhausted), errors.Is(err, errLocal): // C-12, B-42
		return resilience.Abandoned
	case err != nil || resp.StatusCode >= http.StatusInternalServerError:
		return resilience.Failure
	}
	return resilience.Success
}

// failReason is the gateway_upstream_errors_total reason of one attempt, or "" if it did not fail (CA-29.4).
func failReason(resp *http.Response, err error) string {
	var ne net.Error
	switch {
	case err == nil && resp.StatusCode >= http.StatusInternalServerError:
		return obs.Reason5xx
	case err == nil:
		return ""
	case errors.Is(err, errConnect):
		return obs.ReasonConnection
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return obs.ReasonTimeout
	}
	return obs.ReasonConnection
}

// deadlineHit tells the request deadline apart from the client going away.
func (t *transport) deadlineHit(req *http.Request) bool {
	return errors.Is(context.Cause(req.Context()), context.DeadlineExceeded)
}

// retryStatus are the answers worth another attempt (fuente §7.2).
func retryStatus(code int) bool {
	return code == http.StatusBadGateway || code == http.StatusServiceUnavailable || code == http.StatusGatewayTimeout
}

// idempotent methods are retried even after the request was sent (RN-10).
func idempotent(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPut, http.MethodDelete:
		return true
	}
	return false
}

func attemptErr(resp *http.Response, err error) error {
	if err != nil {
		return err
	}
	return fmt.Errorf("upstream answered %d", resp.StatusCode)
}

func closeBody(resp *http.Response) {
	if resp != nil {
		_ = resp.Body.Close()
	}
}

// sleep waits d unless ctx ends first.
func sleep(ctx context.Context, d time.Duration) bool {
	tm := time.NewTimer(d)
	defer tm.Stop()
	select {
	case <-tm.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// attempt sends req to inst. timeout_ms covers connecting and then runs from the end of the body to the
// response headers, like ResponseHeaderTimeout: the client's pace is not the upstream's fault, a
// connection that does not come is (CA-13.7, C-12, D-27, B-40).
func (t *transport) attempt(req *http.Request, r *routing.Route, inst string) (*http.Response, error) {
	target, err := url.Parse(inst)
	if err != nil { // validated at register; this is a safety net
		return nil, fmt.Errorf("upstream %q: %w", inst, err)
	}
	stateOf(req.Context()).upstream = inst
	// One span per attempt, up to the response headers; the upstream continues it (CA-31.3, CA-31.4).
	spanCtx, span := startSpan(req.Context(), "upstream", trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.String("gateway.instance", inst)))
	ctx, cancel := context.WithCancel(spanCtx)
	var asked, connected atomic.Bool // the transport asked for a connection: what fails from there is the upstream's
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn: func(string) { asked.Store(true) },
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	})
	timeout := headerTimeout{d: attemptTimeout(r), cancel: cancel}
	// The pool's dial can outlive the attempt, so it gets the attempt's limit too: timeout_ms, which
	// WebSocket has past the request deadline (RN-26); anything else ends at the deadline anyway (B-51).
	ws := isWebSocket(req)
	limit := timeout.d
	if !ws {
		limit = min(limit, t.remaining(req))
	}
	ctx = withConnectLimit(ctx, limit, ws)
	timeout.start() // connecting is the upstream's part too (B-40)
	out := req.Clone(ctx)
	if out.Body != nil && out.Body != http.NoBody {
		// The transport reads the body once connected: the client's pace pauses the timeout, which starts
		// again at the body's end.
		out.Body = &sentBody{ReadCloser: out.Body, timeout: &timeout}
		if getBody := out.GetBody; getBody != nil { // the transport resends it on a stale connection
			out.GetBody = func() (io.ReadCloser, error) {
				b, err := getBody()
				return &sentBody{ReadCloser: b, timeout: &timeout}, err
			}
		}
	}
	(&httputil.ProxyRequest{Out: out}).SetURL(target)
	obs.Propagator.Inject(ctx, propagation.HeaderCarrier(out.Header))
	resp, err := t.inner.RoundTrip(out)
	if err != nil && !ws && t.remaining(req) <= 0 {
		// The deadline is due, and the connect limit, set to the same instant, may have beaten its timer:
		// the error is the deadline's all the same, so wait for it to cancel the request (CA-13.6, B-52).
		<-req.Context().Done()
	}
	if timeout.stop() { // our timer fired, even if the headers came as it did: the attempt is canceled (B-41)
		if err == nil {
			_ = resp.Body.Close()
			resp = nil
		}
		switch {
		case !connected.Load(): // a timed out connection is a connection error (CA-13.7, CA-29.4)
			err = fmt.Errorf("upstream %s: %w: %w", inst, errConnect, context.DeadlineExceeded)
		case err == nil || errors.Is(err, context.Canceled):
			err = fmt.Errorf("upstream %s: %w", inst, context.DeadlineExceeded)
		}
	} else if err != nil && asked.Load() && !connected.Load() && req.Context().Err() == nil {
		err = fmt.Errorf("%w: %w", errConnect, err) // the transport's own dial or TLS error, timeouts included (B-47)
	}
	if err == nil {
		span.SetAttributes(attribute.Int("http.response.status_code", resp.StatusCode))
	}
	endSpan(span, err)
	if err != nil && !asked.Load() && clientBodyErr(req) == nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		cancel() // net/http refused the request itself (an invalid header): nothing about the instance (B-42)
		return nil, fmt.Errorf("%w: %w", errLocal, err)
	}
	t.report(req, inst, resp, err)
	if err != nil {
		cancel()
		return nil, err
	}
	if rwc, ok := resp.Body.(io.ReadWriteCloser); ok && resp.StatusCode == http.StatusSwitchingProtocols {
		resp.Body = &cancelRWC{rwc, cancel}
		return resp, nil
	}
	resp.Body = &cancelBody{resp.Body, cancel}
	return resp, nil
}

// headerTimeout is timeout_ms of one attempt: started for connecting and once the body is sent, paused
// while the body is sent, stopped at the headers.
type headerTimeout struct {
	d      time.Duration
	cancel func()
	mu     sync.Mutex
	timer  *time.Timer
	done   bool // the headers came, or the attempt ended: a body read after that starts nothing
	fired  bool
}

func (h *headerTimeout) start() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.timer == nil && !h.done {
		h.timer = time.AfterFunc(h.d, h.fire)
	}
}

// fire cancels the attempt unless stop came first; fired is set under the lock before canceling, so a
// stop that comes after sees it (B-41).
func (h *headerTimeout) fire() {
	h.mu.Lock()
	if h.done {
		h.mu.Unlock()
		return
	}
	h.fired = true
	h.mu.Unlock()
	h.cancel()
}

// pause stops the timer until the next start, unless it already fired.
func (h *headerTimeout) pause() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.timer != nil && h.timer.Stop() {
		h.timer = nil
	}
}

// stop ends the timeout and reports whether it fired.
func (h *headerTimeout) stop() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.done = true
	if h.timer != nil {
		h.timer.Stop()
	}
	return h.fired
}

// sentBody pauses the timeout when the upstream transport, connected, starts reading the body, and
// starts it again once the transport has read the whole body, which it does to the end even with a
// Content-Length.
type sentBody struct {
	io.ReadCloser
	timeout *headerTimeout
	reading bool
}

func (b *sentBody) Read(p []byte) (int, error) {
	if !b.reading {
		b.reading = true
		b.timeout.pause()
	}
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF { //nolint:errorlint // Read returns io.EOF itself, never wrapped
		b.timeout.start()
	}
	return n, err
}

// report feeds the passive ejection: a network error, a timeout or a 5xx is an error of the instance
// (CA-03.2). A client that went away or failed to send its body says nothing about the instance.
func (t *transport) report(req *http.Request, inst string, resp *http.Response, err error) {
	if req.Context().Err() != nil || clientBodyErr(req) != nil {
		return
	}
	t.ejector.Report(inst, err == nil && resp.StatusCode < http.StatusInternalServerError)
}

func attemptTimeout(r *routing.Route) time.Duration {
	if r.TimeoutMS <= 0 {
		return defaultAttemptTimeout
	}
	return time.Duration(r.TimeoutMS) * time.Millisecond
}

// clientBody remembers the first error reading the client's body (MaxBytesError, a cut connection,
// the server's ReadTimeout, a stall), which the upstream transport would otherwise return as its own.
type clientBody struct {
	io.ReadCloser
	err      atomic.Pointer[error]
	reading  atomic.Bool  // the upstream transport waits for the client's next bytes
	lastRead atomic.Int64 // UnixNano when the last read returned
	ended    atomic.Bool  // a read returned io.EOF or an error
}

// readGap is how long after a read the body still counts as being read: between two reads of a trickling
// body the transport is not waiting, and a timer firing in that gap must still blame the client.
const readGap = 10 * time.Millisecond

func (b *clientBody) Read(p []byte) (int, error) {
	b.reading.Store(true)
	n, err := b.ReadCloser.Read(p)
	b.lastRead.Store(time.Now().UnixNano())
	b.reading.Store(false)
	if err != nil && err != io.EOF { //nolint:errorlint // Read returns io.EOF itself, never wrapped
		e := err // only this branch takes an address, so a successful Read does not allocate (H-55)
		b.err.CompareAndSwap(nil, &e)
	}
	if err != nil {
		b.ended.Store(true)
	}
	return n, err
}

// stall blames the client when time runs out while the upstream transport waits for its body: a body
// that trickles in stays under the server's ReadTimeout and never fails a read (B-27). An upstream that
// stops reading blocks the transport on the write instead, so it still fails.
func stall(req *http.Request) {
	if b, ok := req.Body.(*clientBody); ok && b.waiting() {
		b.err.CompareAndSwap(nil, &errClientBodySlow)
	}
}

// waiting reports whether the transport is waiting for the client's body: in a read, or between two reads
// of a body that has not ended. An upstream that stops reading leaves the last read far behind, and one
// not yet connected has not read at all.
func (b *clientBody) waiting() bool {
	return b.reading.Load() || !b.ended.Load() && time.Since(time.Unix(0, b.lastRead.Load())) < readGap
}

// clientBodyErr is the error reading req's client body, wrapping errClientBody, or nil.
func clientBodyErr(req *http.Request) error {
	if b, ok := req.Body.(*clientBody); ok {
		if err := b.err.Load(); err != nil {
			return fmt.Errorf("%w: %w", errClientBody, *err)
		}
	}
	return nil
}

// cancelBody ends the attempt's context once the proxy is done with the body.
type cancelBody struct {
	io.ReadCloser
	cancel func()
}

func (b *cancelBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

// cancelRWC is cancelBody for a switched protocol: ReverseProxy needs the body to stay writable.
type cancelRWC struct {
	io.ReadWriteCloser
	cancel context.CancelFunc
}

func (b *cancelRWC) Close() error {
	err := b.ReadWriteCloser.Close()
	b.cancel()
	return err
}
