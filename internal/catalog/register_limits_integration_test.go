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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deivi/api-gateway/internal/platform/db"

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
	// A service of its own cannot move onto echo's prefix: changing public_prefix needs admin (CA-16.13).
	if err := registerAs(pool, "register", discover("other", "/other")); err != nil {
		t.Fatal(err)
	}
	wantForbidden(t, pool, "forbidden: public_prefix change needs admin", discover("other", "/echo"))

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

func TestCA_16_12_CanaryIsCountedByPrefix(t *testing.T) {
	// C-07 (H-60): an admin opened echo-v2 on /echo/hello; it may not join echo's other prefixes on its own.
	pool := dbtest.Start(t)
	full := openapiServer(t, `{"paths":{"/hello":{"get":{}},"/items/{id}":{"get":{}}}}`)
	hello := openapiServer(t, `{"paths":{"/hello":{"get":{}}}}`)
	reg := func(name, url string) catalog.RegisterInput {
		return catalog.RegisterInput{Name: name, UpstreamURL: url, PublicPrefix: ptr("/echo"), AutoDiscover: ptr(true)}
	}
	if err := registerAs(pool, "register", reg("echo", full)); err != nil {
		t.Fatal(err)
	}
	if err := registerAs(pool, "admin", reg("echo-v2", hello)); err != nil {
		t.Fatalf("admin opens the canary on /echo/hello: %v", err)
	}
	if err := registerAs(pool, "register", reg("echo-v2", hello)); err != nil {
		t.Fatalf("the same canary re-registers: %v", err)
	}
	// Same upstream_url, but its spec now also has /items/{id}: a new pair (echo, /echo/items/).
	if _, err := pool.Exec(context.Background(), `UPDATE services SET upstream_url = $1 WHERE name = 'echo-v2'`, full); err != nil {
		t.Fatal(err)
	}
	wantForbidden(t, pool, `forbidden: canary with service "echo" needs admin`, reg("echo-v2", full))
	if err := registerAs(pool, "admin", reg("echo-v2", full)); err != nil {
		t.Fatalf("admin widens the canary: %v", err)
	}
}

func TestCA_16_13_RegisterTokenCannotChangeServiceSettings(t *testing.T) {
	// H-60: one register token for every service could stop any of them through these fields.
	pool := dbtest.Start(t)
	base := catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1"}
	if err := registerAs(pool, "register", base); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		field     string
		same, new func(*catalog.RegisterInput)
	}{
		{"public_prefix", func(in *catalog.RegisterInput) { in.PublicPrefix = ptr("/") }, func(in *catalog.RegisterInput) { in.PublicPrefix = ptr("/echo") }},
		{"health_path", func(in *catalog.RegisterInput) { in.HealthPath = ptr("/health") }, func(in *catalog.RegisterInput) { in.HealthPath = ptr("/nope") }},
		{"health_fail_threshold", func(in *catalog.RegisterInput) { in.HealthFailThreshold = ptr(3) }, func(in *catalog.RegisterInput) { in.HealthFailThreshold = ptr(1) }},
		{"cb_max_failures", func(in *catalog.RegisterInput) { in.CBMaxFailures = ptr(5) }, func(in *catalog.RegisterInput) { in.CBMaxFailures = ptr(1) }},
		{"cb_cooldown_seconds", func(in *catalog.RegisterInput) { in.CBCooldownSeconds = ptr(30) }, func(in *catalog.RegisterInput) { in.CBCooldownSeconds = ptr(3600) }},
	} {
		same, changed := base, base
		c.same(&same)
		c.new(&changed)
		if err := registerAs(pool, "register", same); err != nil {
			t.Errorf("%s with the stored value: %v", c.field, err)
		}
		wantForbidden(t, pool, "forbidden: "+c.field+" change needs admin", changed)
	}
	if err := registerAs(pool, "register", base); err != nil {
		t.Errorf("omitted fields keep the stored ones: %v", err)
	}
	all := base
	all.PublicPrefix, all.HealthPath, all.HealthFailThreshold = ptr("/echo"), ptr("/nope"), ptr(1)
	all.CBMaxFailures, all.CBCooldownSeconds = ptr(1), ptr(3600)
	if err := registerAs(pool, "admin", all); err != nil {
		t.Fatalf("admin changes them: %v", err)
	}
	// A new service with the register token sets them freely: there is nothing stored to protect.
	if err := registerAs(pool, "register", catalog.RegisterInput{Name: "new", UpstreamURL: "http://new:1", CBCooldownSeconds: ptr(60)}); err != nil {
		t.Errorf("new service: %v", err)
	}
}

func TestCA_16_12_AcceptedNestingIsANewOverlapToo(t *testing.T) {
	// T-82 (H-63): RN-27 accepts orders-v2 with only /api/v1/orders/admin because orders has both prefixes,
	// but it shares /api/v1/orders/admin with orders: a canary, which the register token cannot open.
	pool := dbtest.Start(t)
	orders := openapiServer(t, `{"paths":{"/":{"get":{}},"/admin":{"get":{}}}}`)
	admin := openapiServer(t, `{"paths":{"/admin":{"get":{}}}}`)
	if err := registerAs(pool, "register", catalog.RegisterInput{Name: "orders", UpstreamURL: orders, PublicPrefix: ptr("/api/v1/orders"), AutoDiscover: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	v2 := catalog.RegisterInput{Name: "orders-v2", UpstreamURL: admin, PublicPrefix: ptr("/api/v1/orders"), AutoDiscover: ptr(true)}
	wantForbidden(t, pool, `forbidden: canary with service "orders" needs admin`, v2)
	if err := registerAs(pool, "admin", v2); err != nil {
		t.Fatalf("admin accepts the nesting RN-27 allows: %v", err)
	}
}

// secondBegin runs before on the second transaction a Registry opens: between the pre-check of the
// register token and the register itself.
type secondBegin struct {
	db.Beginner
	n      atomic.Int32
	before func()
}

func (s *secondBegin) Begin(ctx context.Context) (pgx.Tx, error) {
	if s.n.Add(1) == 2 {
		s.before()
	}
	return s.Beginner.Begin(ctx)
}

func TestCA_16_10_URLCheckedAgainInTheTransaction(t *testing.T) {
	// T-82 (H-63): an admin moves the service after the register token's pre-check; the transaction,
	// with the row locked, sees it and refuses, instead of putting the old URL back.
	pool := dbtest.Start(t)
	ctx := context.Background()
	if err := registerAs(pool, "register", catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1"}); err != nil {
		t.Fatal(err)
	}
	b := &secondBegin{Beginner: pool, before: func() {
		if _, err := pool.Exec(ctx, `UPDATE services SET upstream_url = 'http://echo:2' WHERE name = 'echo'`); err != nil {
			t.Error(err)
		}
	}}
	_, err := (&catalog.Registry{DB: b, HTTP: http.DefaultClient, MaxBodyBytes: 1 << 20}).Register(ctx,
		catalog.RegisterInput{Name: "echo", UpstreamURL: "http://echo:1", AutoDiscover: ptr(false)}, "register", "r")
	if !errors.Is(err, catalog.ErrForbidden) || err.Error() != "forbidden: upstream_url change needs admin" {
		t.Fatalf("err = %v", err)
	}
	var url string
	if err := pool.QueryRow(ctx, `SELECT upstream_url FROM services WHERE name = 'echo'`).Scan(&url); err != nil || url != "http://echo:2" {
		t.Errorf("upstream_url = %q, %v; the admin's change must stay", url, err)
	}
}
