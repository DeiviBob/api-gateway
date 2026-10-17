//go:build integration

package catalog_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

func ptr[T any](v T) *T { return &v }

func register(t *testing.T, pool *pgxpool.Pool, in catalog.RegisterInput) catalog.RegisterResult {
	t.Helper()
	res, err := catalog.Register(context.Background(), pool, in, "register", "req-1")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestCA_16_1_And_16_3_RegisterStoresDefaults(t *testing.T) {
	pool := dbtest.Start(t)
	res := register(t, pool, catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:8000"})
	if res.Routes != 0 {
		t.Errorf("routes = %d", res.Routes)
	}
	var health, apiVersion string
	var cbMax, cbCool, hft, weight int
	err := pool.QueryRow(context.Background(), `SELECT health_path, api_version, cb_max_failures,
		cb_cooldown_seconds, health_fail_threshold, initial_weight FROM services WHERE name = 'echo'`).
		Scan(&health, &apiVersion, &cbMax, &cbCool, &hft, &weight)
	if err != nil {
		t.Fatal(err)
	}
	if health != "/health" || apiVersion != "v1" || cbMax != 5 || cbCool != 30 || hft != 3 || weight != 100 {
		t.Errorf("defaults: %s %s %d %d %d %d", health, apiVersion, cbMax, cbCool, hft, weight)
	}

	register(t, pool, catalog.RegisterInput{
		Name: "full", UpstreamURL: "http://full:1", PublicPrefix: ptr("/full/"), HealthPath: ptr("/up"),
		APIVersion: ptr("v2"), CBMaxFailures: ptr(9), CBCooldownSeconds: ptr(7), HealthFailThreshold: ptr(1),
		InitialWeight: ptr(50), Version: ptr("1.2.3"),
	})
	var prefix, version string
	err = pool.QueryRow(context.Background(), `SELECT public_prefix, health_path, api_version, cb_max_failures,
		cb_cooldown_seconds, health_fail_threshold, initial_weight, version FROM services WHERE name = 'full'`).
		Scan(&prefix, &health, &apiVersion, &cbMax, &cbCool, &hft, &weight, &version)
	if err != nil {
		t.Fatal(err)
	}
	if prefix != "/full" || health != "/up" || apiVersion != "v2" || cbMax != 9 || cbCool != 7 || hft != 1 || weight != 50 || version != "1.2.3" {
		t.Errorf("stored: %s %s %s %d %d %d %d %s", prefix, health, apiVersion, cbMax, cbCool, hft, weight, version)
	}
}

func TestCA_16_1_RoutesCountsServiceRoutes(t *testing.T) {
	pool := dbtest.Start(t)
	in := catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:8000", AutoDiscover: ptr(false)}
	register(t, pool, in)
	for _, p := range []string{"/a", "/b"} {
		_, err := pool.Exec(context.Background(), `INSERT INTO routes (service_id, source, path_pattern, upstream_url, upstream_urls)
			SELECT id, 'manual', $1, upstream_url, ARRAY[upstream_url] FROM services WHERE name = 'echo'`, p)
		if err != nil {
			t.Fatal(err)
		}
	}
	// CA-16.6: with auto_discover false the routes stay as they are.
	if res := register(t, pool, in); res.Routes != 2 {
		t.Errorf("routes = %d, want 2", res.Routes)
	}
}

func TestCA_16_5_ReRegisterUpdatesSentFieldsAndReactivates(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "echo", UpstreamURL: "http://old:1", HealthPath: ptr("/up")})
	for _, by := range []string{"manual", "health"} {
		_, err := pool.Exec(ctx, `UPDATE services SET is_active = false, deactivated_by = $1,
			registered_at = now() - interval '1 hour' WHERE name = 'echo'`, by)
		if err != nil {
			t.Fatal(err)
		}
		register(t, pool, catalog.RegisterInput{Name: "echo", UpstreamURL: "http://new:1"})
		var url, health string
		var active bool
		var deact *string
		var at time.Time
		err = pool.QueryRow(ctx, `SELECT upstream_url, health_path, is_active, deactivated_by, registered_at
			FROM services WHERE name = 'echo'`).Scan(&url, &health, &active, &deact, &at)
		if err != nil {
			t.Fatal(err)
		}
		if url != "http://new:1" || health != "/up" || !active || deact != nil || time.Since(at) > time.Minute {
			t.Errorf("%s: url=%s health=%s active=%v deact=%v at=%v", by, url, health, active, deact, at)
		}
	}
}

func TestCA_16_8_And_23_1_VersionNotifyAndAuditInSameTx(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "LISTEN gateway_config"); err != nil {
		t.Fatal(err)
	}

	register(t, pool, catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1"})
	register(t, pool, catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:2"})

	var version int64
	if err := pool.QueryRow(ctx, "SELECT version FROM config_state").Scan(&version); err != nil || version != 2 {
		t.Fatalf("version = %d, %v", version, err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for want := range []string{"1", "2"} {
		n, err := conn.Conn().WaitForNotification(waitCtx)
		if err != nil || n.Payload != []string{"1", "2"}[want] {
			t.Fatalf("notification %d = %+v, %v", want, n, err)
		}
	}

	rows, err := pool.Query(ctx, `SELECT actor, action, target, before IS NULL, after->>'upstream_url', result, request_id
		FROM audit_log ORDER BY at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type row struct {
		actor, action, target, after, result, reqID string
		noBefore                                    bool
	}
	var got []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.actor, &r.action, &r.target, &r.noBefore, &r.after, &r.result, &r.reqID); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	want := []row{
		{"register", "service.register", "echo", "http://echo:1", "ok", "req-1", true},
		{"register", "service.register", "echo", "http://echo:2", "ok", "req-1", false},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("audit = %+v", got)
	}
}
