package gateway

import (
	"net"
	"sync"
)

// Hijacked keeps the connections taken over by WebSocket (and later gRPC streams): http.Server.Shutdown
// does not wait for them nor close them, so the shutdown closes them itself at the end of the grace period.
type Hijacked struct {
	mu    sync.Mutex
	conns map[*trackedConn]struct{}
}

// NewHijacked returns an empty registry.
func NewHijacked() *Hijacked { return &Hijacked{conns: map[*trackedConn]struct{}{}} }

// Len is the number of connections still open.
func (h *Hijacked) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns)
}

// CloseAll closes every connection still open.
func (h *Hijacked) CloseAll() {
	h.mu.Lock()
	conns := make([]*trackedConn, 0, len(h.conns))
	for c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
}

// Track registers c until it closes and returns the connection to use instead of c.
func (h *Hijacked) Track(c net.Conn) net.Conn {
	tc := &trackedConn{Conn: c, h: h}
	h.mu.Lock()
	h.conns[tc] = struct{}{}
	h.mu.Unlock()
	return tc
}

// trackedConn leaves the registry when closed, by either side.
type trackedConn struct {
	net.Conn
	h    *Hijacked
	once sync.Once
}

func (c *trackedConn) Close() error {
	c.once.Do(func() {
		c.h.mu.Lock()
		delete(c.h.conns, c)
		c.h.mu.Unlock()
	})
	return c.Conn.Close()
}
