package obs

import (
	"io"
	"log/slog"
)

// NewLogger returns a JSON logger at INFO level that writes to w.
func NewLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
}
