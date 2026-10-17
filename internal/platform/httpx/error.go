package httpx

import "net/http"

// Error writes a plain-text error and keeps the request id on the response.
// A 500 must never carry internal detail: callers log the cause and pass a generic msg.
func Error(w http.ResponseWriter, r *http.Request, status int, msg string) {
	if id := RequestID(r.Context()); id != "" {
		w.Header().Set(RequestIDHeader, id)
	}
	http.Error(w, msg, status)
}
