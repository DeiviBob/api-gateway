//go:build integration

package catalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

func TestCA_19_1_19_2_19_3_HotChanges(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	manual, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	found, _, err := r.CreateRoute(ctx, newRoute("orders", "/found"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE routes SET source = 'openapi' WHERE id = $1`, found.ID); err != nil {
		t.Fatal(err)
	}
	urls := []string{"http://orders-1:8000", "http://orders-2:8000"}
	for _, c := range []struct {
		action, pin string
		call        func(id string) (string, error)
	}{
		{"route.update_weight", "weight", func(id string) (string, error) { return r.SetWeight(ctx, id, 5, "admin", "req-h") }},
		{"route.update_rate_limit", "rate_limit_rpm", func(id string) (string, error) { return r.SetRateLimit(ctx, id, 60, "admin", "req-h") }},
		{"route.replace_upstreams", "upstream_urls", func(id string) (string, error) { return r.ReplaceUpstreams(ctx, id, urls, "admin", "req-h") }},
	} {
		for _, id := range []string{manual.ID, found.ID} {
			before := counts(t, pool)
			auditID, err := c.call(id)
			if err != nil {
				t.Fatalf("%s: %v", c.action, err)
			}
			if after := counts(t, pool); after != [3]int64{before[0], before[1] + 1, before[2] + 1} {
				t.Errorf("%s: counts %v → %v", c.action, before, after)
			}
			var action, target, result, reqID string
			var prev, next json.RawMessage
			if err := pool.QueryRow(ctx, `SELECT action, target, result, request_id, before, after FROM audit_log WHERE id = $1`, auditID).
				Scan(&action, &target, &result, &reqID, &prev, &next); err != nil || action != c.action || target != id || result != "ok" ||
				reqID != "req-h" || len(prev) == 0 || len(next) == 0 {
				t.Errorf("%s audit: %s %s %s %s %v", c.action, action, target, result, reqID, err)
			}
		}
		// Only a discovered route pins the field, so the next register keeps it (CA-17.7).
		var pinnedManual, pinnedFound []string
		if err := pool.QueryRow(ctx, `SELECT (SELECT pinned_fields FROM routes WHERE id = $1), (SELECT pinned_fields FROM routes WHERE id = $2)`,
			manual.ID, found.ID).Scan(&pinnedManual, &pinnedFound); err != nil || len(pinnedManual) != 0 || !slices.Contains(pinnedFound, c.pin) {
			t.Errorf("%s pins: manual %v, found %v, %v", c.action, pinnedManual, pinnedFound, err)
		}
	}

	_, loaded, err := catalog.LoadActive(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range loaded {
		if got.Weight != 5 || got.RateLimitRPM != 60 || !slices.Equal(got.UpstreamURLs, urls) || got.UpstreamURL != urls[0] {
			t.Errorf("route = %+v", got)
		}
	}
	// Pins accumulate without repeats.
	if _, err := r.SetWeight(ctx, found.ID, 6, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	var pinned []string
	if err := pool.QueryRow(ctx, `SELECT pinned_fields FROM routes WHERE id = $1`, found.ID).Scan(&pinned); err != nil ||
		!slices.Equal(pinned, []string{"rate_limit_rpm", "upstream_urls", "weight"}) {
		t.Errorf("pinned = %v, %v", pinned, err)
	}
}

func TestCA_19_2_ZeroDisablesTheLimit(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	in := newRoute("orders", "/orders")
	in.RateLimitRPM = 60
	created, _, err := r.CreateRoute(ctx, in, "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetRateLimit(ctx, created.ID, 0, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	var rpm int
	if err := pool.QueryRow(ctx, `SELECT rate_limit_rpm FROM routes WHERE id = $1`, created.ID).Scan(&rpm); err != nil || rpm != 0 {
		t.Errorf("rpm = %d, %v", rpm, err)
	}
}

func TestCA_19_4_UnknownRouteIsNotFound(t *testing.T) {
	pool := dbtest.Start(t)
	r := catalog.NewRegistry(pool, 1<<20)
	ctx := context.Background()
	before := counts(t, pool)
	const missing = "7f1d4fae-7dec-11d0-a765-00a0c91e6bf6"
	for name, call := range map[string]func() error{
		"weight": func() error { _, err := r.SetWeight(ctx, missing, 1, "admin", "r"); return err },
		"rate":   func() error { _, err := r.SetRateLimit(ctx, missing, 1, "admin", "r"); return err },
		"upstreams": func() error {
			_, err := r.ReplaceUpstreams(ctx, missing, []string{"http://a:1"}, "admin", "r")
			return err
		},
	} {
		if err := call(); !errors.Is(err, catalog.ErrNotFound) || err.Error() != "route not found" {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if after := counts(t, pool); after != before {
		t.Errorf("changed: %v → %v", before, after)
	}
}

func TestCA_19_1_WeightLimitsAreInclusive(t *testing.T) {
	// T-82 (H-40, m4): 0 (drain a version) and 100 are valid weights.
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	route, _, err := r.CreateRoute(ctx, newRoute("orders", "/orders"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []int{0, 100} {
		if _, err := r.SetWeight(ctx, route.ID, w, "admin", "r"); err != nil {
			t.Errorf("weight %d: %v", w, err)
		}
	}
	for _, w := range []int{-1, 101} {
		if _, err := r.SetWeight(ctx, route.ID, w, "admin", "r"); !errors.Is(err, catalog.ErrInvalid) {
			t.Errorf("weight %d: %v", w, err)
		}
	}
}
