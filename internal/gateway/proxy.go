package gateway

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/config"
	"github.com/deivi/api-gateway/internal/platform/httpx"
)

// newTransport is the upstream pool of RNF-10. Connecting has no limit of its own: DefaultTransport's
// 30 s dial and 10 s TLS handshake would cut a longer timeout_ms, which covers connecting (CA-13.7, B-47).
func newTransport() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConns = config.UpstreamMaxIdleConns
	tr.MaxIdleConnsPerHost = config.UpstreamMaxIdleConnsPerHost
	tr.IdleConnTimeout = config.UpstreamIdleConnTimeout
	tr.DialContext = (&net.Dialer{KeepAlive: 30 * time.Second}).DialContext
	tr.TLSHandshakeTimeout = 0
	return tr
}

// newProxy forwards through rt, which picks the instance of each attempt. ReverseProxy drops hop-by-hop
// headers both ways and, with Rewrite, the incoming X-Forwarded-* and Forwarded (CA-04.5).
// copyBufferSize is what ReverseProxy allocates per response when it has no BufferPool (32 KB).
const copyBufferSize = 32 << 10

// bufferPool reuses the response copy buffers: without it each request allocated 32 KB (H-65).
type bufferPool struct{ p sync.Pool }

func (b *bufferPool) Get() []byte {
	if buf, ok := b.p.Get().(*[]byte); ok {
		return *buf
	}
	return make([]byte, copyBufferSize)
}

func (b *bufferPool) Put(buf []byte) { b.p.Put(&buf) }

func newProxy(rt http.RoundTripper, trusted []netip.Prefix, log *slog.Logger) http.Handler {
	rp := &httputil.ReverseProxy{
		Transport:  rt,
		BufferPool: &bufferPool{},
		Rewrite: func(pr *httputil.ProxyRequest) {
			m := pr.In.Context().Value(matchKey{}).(match)
			// RawPath keeps reserved escapes like %3B, which net/url would send decoded (H-26).
			// The transport joins it with the instance's URL (ProxyRequest.SetURL) on each attempt.
			pr.Out.URL.Path, pr.Out.URL.RawPath = upstreamPath(m.path, m.raw, m.route.PublicPrefix, m.route.StripPrefix)
			if string(m.route.AuthType) == auth.APIKey { // the key never reaches the upstream (CA-09.6)
				pr.Out.URL.RawQuery = withoutParam(pr.Out.URL.RawQuery, auth.APIKeyParam)
			}
			applyFilters(pr.Out.Header, m.route.RequestFilters(), pr.In)
			// Some servers merge request trailers into the headers, past every filter above (B-28): only
			// gRPC has a use for them, and even there the identity ones go (H-66).
			if strings.HasPrefix(pr.In.Header.Get("Content-Type"), "application/grpc") {
				for k := range pr.Out.Trailer {
					if isIdentityHeader(k) {
						delete(pr.Out.Trailer, k)
					}
				}
			} else {
				pr.Out.Trailer = nil
			}
			// The gateway's server already answers the client's 100-continue as the body is read; passed on,
			// the transport would wait for the upstream's 100 inside timeout_ms, and a healthy upstream that
			// never sends one (RFC 9110 §10.1.1) would fail every attempt (B-43).
			pr.Out.Header.Del("Expect")
			setForwarded(pr, trusted)
			// ReverseProxy re-adds any Upgrade; h2c would tunnel past routing, so only websocket (HU-05) passes (B-17).
			if !strings.EqualFold(pr.Out.Header.Get("Upgrade"), "websocket") {
				pr.Out.Header.Del("Upgrade")
				pr.Out.Header.Del("Connection")
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			for k := range resp.Header {
				if strings.HasPrefix(k, "Access-Control-") { // only the gateway answers CORS (RN-18)
					resp.Header.Del(k)
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			// Before its headers, net/http reads an unread body to reuse the connection; closing it
			// instead sends the answer now (T6, T9, B-39).
			if bodyPending(r) {
				w.Header().Set("Connection", "close")
			}
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok { // a chunked body went over the limit (CA-07.2)
				httpx.Error(w, r, http.StatusRequestEntityTooLarge, bodyTooLarge)
				return
			}
			if errors.Is(err, errClientBody) { // a cut or stalled body is the client's, not a 5xx (B-27)
				log.Warn("client body error", "request_id", httpx.RequestID(r.Context()), "error", err)
				if ne, ok := errors.AsType[net.Error](err); errors.Is(err, errClientBodySlow) || (ok && ne.Timeout()) {
					httpx.Error(w, r, http.StatusRequestTimeout, "request timeout")
					return
				}
				httpx.Error(w, r, http.StatusBadRequest, "invalid request body")
				return
			}
			log.Error("upstream error", "request_id", httpx.RequestID(r.Context()), "error", err)
			switch {
			case errors.Is(err, errCircuitOpen): // CA-14.1, also for a WebSocket (CA-05.3)
				httpx.Error(w, r, http.StatusServiceUnavailable, "service unavailable")
				return
			case isWebSocket(r): // a failed handshake, or an answer ReverseProxy cannot switch to (CA-05.4)
				httpx.Error(w, r, http.StatusBadGateway, errWebSocket.Error())
				return
			case errors.Is(err, errDeadline): // CA-13.6
				httpx.Error(w, r, http.StatusGatewayTimeout, "gateway timeout")
				return
			}
			httpx.Error(w, r, http.StatusBadGateway, "upstream unavailable") // CA-13.5
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Wrapped before ReverseProxy, which defers closing the body it was given.
		if r.Body != nil && r.Body != http.NoBody {
			r.Body = &earlyCloseBody{ReadCloser: r.Body}
		}
		rp.ServeHTTP(w, r)
	})
}

// earlyCloseBody closes a client body that has not ended without waiting for it. net/http's Close reads
// up to 256 KiB of the body to reuse the connection, so ReverseProxy closing it after an error, or the
// upstream transport after a refused dial, held the answer until the server's ReadTimeout (B-39). The
// server still reads it after the handler, behind the answer, before closing the connection.
type earlyCloseBody struct {
	io.ReadCloser
	ended atomic.Bool // a read returned io.EOF or an error
}

// bodyPending reports whether r's client body has not ended. The transport wraps it in a clientBody
// before an attempt.
func bodyPending(r *http.Request) bool {
	switch b := r.Body.(type) {
	case *earlyCloseBody:
		return !b.ended.Load()
	case *clientBody:
		return !b.ended.Load()
	}
	return false
}

func (b *earlyCloseBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil {
		b.ended.Store(true)
	}
	return n, err
}

func (b *earlyCloseBody) Close() error {
	if b.ended.Load() {
		return b.ReadCloser.Close()
	}
	go func() { _ = b.ReadCloser.Close() }()
	return nil
}

// upstreamPath strips the service prefix on a segment boundary (CA-04.1 to CA-04.4), from both
// the decoded path and its escaped form; they have the same segments (routing.Normalize).
func upstreamPath(path, raw, prefix string, strip bool) (string, string) {
	if !strip || prefix == "" {
		return path, raw
	}
	rest, ok := strings.CutPrefix(path, prefix)
	if !ok || (rest != "" && rest[0] != '/') {
		return path, raw
	}
	n := strings.Count(prefix, "/")
	segs := strings.SplitN(raw, "/", n+2)
	if rest == "" || len(segs) < n+2 {
		return "/", "/"
	}
	return rest, "/" + segs[n+1]
}

// setForwarded appends the peer to X-Forwarded-For and sets Host and Proto (CA-04.5, CA-04.6).
// The incoming Proto is kept only from a trusted proxy; the gateway itself speaks plain http.
func setForwarded(pr *httputil.ProxyRequest, trusted []netip.Prefix) {
	// ReverseProxy drops only the canonical names, and WSGI, PHP and Rack read the "_" spellings as the
	// same variable: none of the client's goes through (B-48, as B-25 for the identity).
	for k := range pr.Out.Header {
		if slices.ContainsFunc(forwardingHeaders, func(name string) bool { return equalFoldDash(k, name) }) {
			delete(pr.Out.Header, k)
		}
	}
	peer, _, err := net.SplitHostPort(pr.In.RemoteAddr)
	if err != nil {
		peer = pr.In.RemoteAddr
	}
	xff := peer
	if prior := pr.In.Header.Values("X-Forwarded-For"); len(prior) > 0 {
		xff = strings.Join(prior, ", ") + ", " + peer
	}
	pr.Out.Header.Set("X-Forwarded-For", xff)
	pr.Out.Header.Set("X-Forwarded-Host", pr.In.Host)

	proto := "http"
	if in := pr.In.Header.Get("X-Forwarded-Proto"); (in == "http" || in == "https") && isTrusted(peer, trusted) {
		proto = in
	}
	pr.Out.Header.Set("X-Forwarded-Proto", proto)
}

var forwardingHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"}

func isTrusted(peer string, trusted []netip.Prefix) bool {
	ip, err := netip.ParseAddr(peer)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// withoutParam drops every name=value pair of name and leaves the rest of the query byte for byte, so
// the upstream sees the other parameters exactly as the client sent them.
func withoutParam(rawQuery, name string) string {
	if rawQuery == "" {
		return ""
	}
	pairs := strings.Split(rawQuery, "&")
	kept := pairs[:0]
	for _, p := range pairs {
		k, _, _ := strings.Cut(p, "=")
		if dk, err := url.QueryUnescape(k); err != nil || dk != name {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "&")
}
