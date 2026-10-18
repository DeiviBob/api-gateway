package routing

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// PollInterval is the backup reload of D-05: it catches a change whose notice never arrived (CA-25.5).
const PollInterval = 30 * time.Second

// pollTimeout bounds each check, so a hung database does not stall the loop.
const pollTimeout = 5 * time.Second

// ReloadIfNewer rebuilds only when version is newer than the loaded table, so a notice or a check that
// brings nothing new costs no rebuild (D-06). With no table yet it always loads.
func (rl *Reloader) ReloadIfNewer(ctx context.Context, version int64) error {
	if cur := rl.Current(); cur != nil && version <= cur.Version {
		return nil
	}
	return rl.Reload(ctx)
}

// Poll compares the stored version with the loaded one every PollInterval and reloads when it moved.
// Failures are logged and retried on the next tick; it returns when ctx ends.
func (rl *Reloader) Poll(ctx context.Context, version func(context.Context) (int64, error), log *slog.Logger) {
	tick := time.NewTicker(PollInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if err := rl.Check(ctx, version); err != nil {
			log.Error("backup reload failed", "error", err)
		}
	}
}

// Check reads the stored version and reloads if it is newer than the loaded one.
func (rl *Reloader) Check(ctx context.Context, version func(context.Context) (int64, error)) error {
	ctx, cancel := context.WithTimeout(ctx, pollTimeout)
	defer cancel()
	v, err := version(ctx)
	if err != nil {
		return fmt.Errorf("routing: read version: %w", err)
	}
	return rl.ReloadIfNewer(ctx, v)
}
