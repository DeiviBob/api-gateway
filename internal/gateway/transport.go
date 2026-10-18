package gateway

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

// defaultAttemptTimeout applies when the route's timeout_ms is ≤ 0 (CA-13.7).
const defaultAttemptTimeout = 5 * time.Second

// transport is the proxy's RoundTripper: each attempt picks an instance, has its own timeout and
// reports to the passive ejection.
type transport struct {
	inner   http.RoundTripper
	bal     *balancer
	ejector *resilience.Ejector
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	m := req.Context().Value(matchKey{}).(match)
	inst := t.bal.pick(m.route, "")
	return t.attempt(req, m.route, inst)
}

// attempt sends req to inst. The timeout covers the whole attempt, body included (D-08), except for
// a protocol switch, where it only covers the handshake.
func (t *transport) attempt(req *http.Request, r *routing.Route, inst string) (*http.Response, error) {
	target, err := url.Parse(inst)
	if err != nil { // validated at register; this is a safety net
		return nil, fmt.Errorf("upstream %q: %w", inst, err)
	}
	ctx, cancel := context.WithCancel(req.Context())
	timer := time.AfterFunc(attemptTimeout(r), cancel)
	out := req.Clone(ctx)
	(&httputil.ProxyRequest{Out: out}).SetURL(target)
	resp, err := t.inner.RoundTrip(out)
	t.report(req, inst, resp, err)
	if err != nil {
		cancel()
		if timer.Stop() || !errors.Is(err, context.Canceled) {
			return nil, err
		}
		return nil, fmt.Errorf("upstream %s: %w", inst, context.DeadlineExceeded) // our timer fired
	}
	if rwc, ok := resp.Body.(io.ReadWriteCloser); ok && resp.StatusCode == http.StatusSwitchingProtocols {
		timer.Stop()
		resp.Body = &cancelRWC{rwc, cancel}
		return resp, nil
	}
	resp.Body = &cancelBody{resp.Body, func() { timer.Stop(); cancel() }}
	return resp, nil
}

// report feeds the passive ejection: a network error, a timeout or a 5xx is an error of the instance
// (CA-03.2). A client that went away says nothing about the instance.
func (t *transport) report(req *http.Request, inst string, resp *http.Response, err error) {
	if req.Context().Err() != nil {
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
