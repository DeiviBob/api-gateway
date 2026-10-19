//go:build integration

package catalog_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

// registerAs is Register with the given actor; the error is the caller's to check.
func registerAs(pool *pgxpool.Pool, actor string, in catalog.RegisterInput) error {
	if in.AutoDiscover == nil {
		in.AutoDiscover = ptr(false)
	}
	_, err := catalog.NewRegistry(pool, 1<<20).Register(context.Background(), in, actor, "req-limits")
	return err
}

// snapshot is what a refused register must leave as it was: services, routes and the config version.
func snapshot(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var s string
	err := pool.QueryRow(context.Background(), `SELECT concat_ws('|',
		(SELECT jsonb_agg(to_jsonb(s.*) ORDER BY name) FROM services s),
		(SELECT jsonb_agg(to_jsonb(r.*) ORDER BY id) FROM routes r),
		(SELECT version FROM config_state),
		(SELECT count(*) FROM audit_log))`).Scan(&s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func wantForbidden(t *testing.T, pool *pgxpool.Pool, msg string, in catalog.RegisterInput) {
	t.Helper()
	before := snapshot(t, pool)
	err := registerAs(pool, "register", in)
	if !errors.Is(err, catalog.ErrForbidden) || err.Error() != msg {
		t.Fatalf("register %s: err = %v, want %q", in.Name, err, msg)
	}
	if after := snapshot(t, pool); after != before {
		t.Errorf("a refused register changed something:\nbefore %s\nafter  %s", before, after)
	}
}

func TestCA_16_10_RegisterTokenCannotMoveAService(t *testing.T) {
	pool := dbtest.Start(t)
	if err := registerAs(pool, "register", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1"}); err != nil {
		t.Fatal(err)
	}
	if err := registerAs(pool, "register", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1"}); err != nil {
		t.Fatalf("a restart with the same upstream_url: %v", err)
	}
	wantForbidden(t, pool, "forbidden: upstream_url change needs admin", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://evil:1"})
	// The refused URL is never fetched: the gateway must not GET what it is about to refuse (SSRF, H-13).
	var hits atomic.Int32
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"paths":{}}`))
	}))
	t.Cleanup(evil.Close)
	wantForbidden(t, pool, "forbidden: upstream_url change needs admin", catalog.RegisterInput{Name: "echo", UpstreamURL: evil.URL, AutoDiscover: ptr(true)})
	if n := hits.Load(); n != 0 {
		t.Errorf("the refused upstream_url was fetched %d times", n)
	}
	if err := registerAs(pool, "admin", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:2"}); err != nil {
		t.Fatalf("admin moves it: %v", err)
	}
}

func TestCA_16_11_RegisterTokenDoesNotReviveWhatAnAdminStopped(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	if err := registerAs(pool, "register", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1"}); err != nil {
		t.Fatal(err)
	}
	deactivate := func(by string) {
		if _, err := pool.Exec(ctx, `UPDATE services SET is_active = false, deactivated_by = $1 WHERE name = 'echo'`, by); err != nil {
			t.Fatal(err)
		}
	}
	active := func() bool {
		var a bool
		if err := pool.QueryRow(ctx, `SELECT is_active FROM services WHERE name = 'echo'`).Scan(&a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	deactivate("manual")
	wantForbidden(t, pool, "forbidden: service deactivated by an admin", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1"})
	if err := registerAs(pool, "admin", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1"}); err != nil || !active() {
		t.Fatalf("admin revives it: %v, active %v", err, active())
	}
	deactivate("health")
	if err := registerAs(pool, "register", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1"}); err != nil || !active() {
		t.Fatalf("register revives a health deactivation: %v, active %v", err, active())
	}
}

func TestCA_16_12_NewCanaryWithAnotherServiceNeedsAdmin(t *testing.T) {
	// H-29: with the register token, intruder took part of echo's traffic by sharing its prefix.
	pool := dbtest.Start(t)
	url := openapiServer(t, `{"paths":{"/hello":{"get":{}},"/items/{id}":{"get":{}}}}`)
	discover := func(name, prefix string) catalog.RegisterInput {
		return catalog.RegisterInput{Name: name, UpstreamURL: url, PublicPrefix: ptr(prefix), AutoDiscover: ptr(true)}
	}
	if err := registerAs(pool, "register", discover("echo", "/echo")); err != nil {
		t.Fatal(err)
	}
	wantForbidden(t, pool, `forbidden: canary with service "echo" needs admin`, discover("intruder", "/echo"))
	// A service of its own moved onto echo's prefix is a new overlap too.
	if err := registerAs(pool, "register", discover("other", "/other")); err != nil {
		t.Fatal(err)
	}
	wantForbidden(t, pool, `forbidden: canary with service "echo" needs admin`, discover("other", "/echo"))

	// An admin opens the canary once; from then on both re-register with the register token (fuente §9.5).
	if err := registerAs(pool, "admin", catalog.RegisterInput{Name: "echo-v2", UpstreamURL: url, PublicPrefix: ptr("/echo"), AutoDiscover: ptr(true), InitialWeight: ptr(0)}); err != nil {
		t.Fatalf("admin opens the canary: %v", err)
	}
	for _, name := range []string{"echo-v2", "echo"} {
		if err := registerAs(pool, "register", discover(name, "/echo")); err != nil {
			t.Errorf("%s re-registers: %v", name, err)
		}
	}
	// A third version is still a new overlap, with both of them: the first one is named.
	wantForbidden(t, pool, `forbidden: canary with service "echo" needs admin`, discover("echo-v3", "/echo"))
}

func TestCA_16_10_ConcurrentFirstRegistersCannotMoveTheService(t *testing.T) {
	// B-29 (H-59): two first registers of the same name used to both pass, the second overwriting the url.
	pool := dbtest.Start(t)
	urls := []string{"http://a:1", "http://b:1"}
	for i := range 20 {
		name := fmt.Sprintf("svc%d", i)
		errs := make([]error, len(urls))
		var wg sync.WaitGroup
		start := make(chan struct{})
		for j, u := range urls {
			wg.Go(func() {
				<-start
				errs[j] = registerAs(pool, "register", catalog.RegisterInput{Name: name, UpstreamURL: u})
			})
		}
		close(start)
		wg.Wait()
		var winner string
		for j, err := range errs {
			switch {
			case err == nil && winner == "":
				winner = urls[j]
			case err == nil:
				t.Fatalf("%s: both registers passed", name)
			case !errors.Is(err, catalog.ErrForbidden):
				t.Fatalf("%s: err = %v", name, err)
			}
		}
		var stored string
		if err := pool.QueryRow(context.Background(), `SELECT upstream_url FROM services WHERE name = $1`, name).Scan(&stored); err != nil || stored != winner {
			t.Fatalf("%s: stored %q, %v; want the accepted %q", name, stored, err, winner)
		}
	}
}
