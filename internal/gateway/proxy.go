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

// newTransport is the upstream pool of RNF-10. timeout_ms covers connecting (CA-13.7), so DefaultTransport's
// 30 s dial and 10 s TLS handshake would cut a longer one (B-47). Both end at limit, the request deadline,
// past any timeout_ms: net/http dials with context.WithoutCancel, so nothing else ends an abandoned one (B-49).
func newTransport(limit time.Duration) *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConns = config.UpstreamMaxIdleConns
	tr.MaxIdleConnsPerHost = config.UpstreamMaxIdleConnsPerHost
	tr.IdleConnTimeout = config.UpstreamIdleConnTimeout
	tr.DialContext = (&net.Dialer{Timeout: limit, KeepAlive: 30 * time.Second}).DialContext
	tr.TLSHandshakeTimeout = limit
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
			stripped := ""
			if _, ok := cutPublicPrefix(m.path, m.route.PublicPrefix, m.route.StripPrefix); ok {
				stripped = m.route.PublicPrefix
			}
			setForwarded(pr, trusted, stripped)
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
	rest, ok := cutPublicPrefix(path, prefix, strip)
	if !ok {
		return path, raw
	}
	n := strings.Count(prefix, "/")
	segs := strings.SplitN(raw, "/", n+2)
	if rest == "" || len(segs) < n+2 {
		return "/", "/"
	}
	return rest, "/" + segs[n+1]
}

// cutPublicPrefix is what is left of path once strip_prefix takes off the public prefix, and whether it did.
func cutPublicPrefix(path, prefix string, strip bool) (string, bool) {
	if !strip || prefix == "" {
		return path, false
	}
	rest, ok := strings.CutPrefix(path, prefix)
	if !ok || (rest != "" && rest[0] != '/') {
		return path, false
	}
	return rest, true
}

// setForwarded says what the upstream is told about the client and the public URL (CA-04.5, CA-04.6,
// CA-04.8): X-Forwarded-For, -Host and -Proto, X-Real-IP, and X-Forwarded-Prefix when strip_prefix took a
// prefix off. Whatever the client sent of these is dropped first, in any spelling. Only a trusted proxy's
// chain, and its port, scheme and the like, are kept, in their canonical spelling; the incoming Proto is
// kept only from it too, because the gateway itself speaks plain http.
func setForwarded(pr *httputil.ProxyRequest, trusted []netip.Prefix, strippedPrefix string) {
	peer, _, err := net.SplitHostPort(pr.In.RemoteAddr)
	if err != nil {
		peer = pr.In.RemoteAddr
	}
	fromProxy := isTrusted(peer, trusted)
	// ReverseProxy drops only some canonical names, and WSGI, PHP and Rack read the "_" spellings as the
	// same variable: none of the client's goes through (B-48 as B-25 for the identity; C-13).
	for k := range pr.Out.Header {
		switch {
		case slices.ContainsFunc(gatewayHeaders, func(name string) bool { return equalFoldDash(k, name) }):
			delete(pr.Out.Header, k)
		case slices.ContainsFunc(proxyHeaders, func(name string) bool { return equalFoldDash(k, name) }):
			if !fromProxy || !slices.Contains(proxyHeaders, k) {
				delete(pr.Out.Header, k)
			}
		}
	}
	xff := peer
	if prior := pr.In.Header.Values("X-Forwarded-For"); fromProxy && len(prior) > 0 {
		xff = strings.Join(prior, ", ") + ", " + peer
	}
	pr.Out.Header.Set("X-Forwarded-For", xff)
	pr.Out.Header.Set("X-Forwarded-Host", pr.In.Host)
	realIP := peer
	if ip := httpx.ClientIP(pr.In, trusted); ip.IsValid() { // the client the rate limit counts (CA-12.7)
		realIP = ip.String()
	}
	pr.Out.Header.Set("X-Real-IP", realIP)
	if strippedPrefix != "" {
		pr.Out.Header.Set("X-Forwarded-Prefix", strippedPrefix)
	}

	proto := "http"
	if in := pr.In.Header.Get("X-Forwarded-Proto"); (in == "http" || in == "https") && fromProxy {
		proto = in
	}
	pr.Out.Header.Set("X-Forwarded-Proto", proto)
}

// gatewayHeaders are the ones only the gateway says; proxyHeaders are also a trusted proxy's, in the
// canonical spelling. Both are written the way http.CanonicalHeaderKey gives them.
var (
	gatewayHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-Ip", "X-Forwarded-Prefix"}
	proxyHeaders   = []string{"X-Forwarded-Port", "X-Forwarded-Ssl", "X-Forwarded-Scheme", "X-Forwarded-Server", "True-Client-Ip"}
)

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
