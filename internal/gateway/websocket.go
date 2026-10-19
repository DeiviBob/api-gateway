package gateway

import (
	"errors"
	"net/http"
	"strings"

	"github.com/deivi/api-gateway/internal/resilience"
	"github.com/deivi/api-gateway/internal/routing"
)

// errWebSocket is a failed handshake with the upstream: 502 `websocket proxy failed` (CA-05.4).
var errWebSocket = errors.New("websocket proxy failed")

// isWebSocket is fuente §6.5: Upgrade: websocket and a Connection that lists upgrade, any case.
func isWebSocket(r *http.Request) bool {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return false
	}
	for _, v := range r.Header.Values("Connection") {
		for opt := range strings.SplitSeq(v, ",") {
			if strings.EqualFold(strings.TrimSpace(opt), "upgrade") {
				return true
			}
		}
	}
	return false
}

// webSocket is the single attempt of a handshake: same breaker and balancing as any request, but no
// retries and no request deadline; the route's timeout only covers the handshake (RN-26). Each
// connection stays on one instance. The public server's write timeout does not reach it either:
// net/http clears the connection's deadlines when ReverseProxy hijacks it (CA-05.6).
func (t *transport) webSocket(req *http.Request, r *routing.Route, done func(resilience.Outcome)) (*http.Response, error) {
	resp, err := t.attempt(req, r, t.bal.pick(r, ""))
	done(outcome(req, resp, err))
	if err := clientBodyErr(req); err != nil { // B-27
		closeBody(resp)
		return nil, err
	}
	if reason := failReason(resp, err); reason != "" && req.Context().Err() == nil {
		t.metrics.UpstreamError(r.ServiceName, reason)
	}
	if err != nil {
		return nil, errors.Join(errWebSocket, err)
	}
	return resp, nil
}
