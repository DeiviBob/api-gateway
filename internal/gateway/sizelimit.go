package gateway

import (
	"net/http"

	"github.com/deivi/api-gateway/internal/platform/httpx"
)

const bodyTooLarge = "request body too large"

// sizeLimit rejects a declared Content-Length above the limit (CA-07.1) and caps the read of any other
// body, so a chunked one fails mid-stream and never reaches the upstream whole (CA-07.2); the proxy's
// ErrorHandler turns that failure into the same 413.
func sizeLimit(limit int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > limit {
			httpx.Error(w, r, http.StatusRequestEntityTooLarge, bodyTooLarge)
			return
		}
		if r.Body != nil && r.Body != http.NoBody {
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}
