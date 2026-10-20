//go:build integration

package admin_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/admin"
	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
	"github.com/deivi/api-gateway/internal/routing"
)

const (
	auditAdminTok    = "admin-token-0123456789abcdef"
	auditReadonlyTok = "readonly-token-0123456789abcd"
	auditRegisterTok = "register-token-0123456789abcd"
)

type auditEnv struct {
	h    http.Handler
	pool *pgxpool.Pool
	reg  *catalog.Registry
}

func newAuditEnv(t *testing.T) auditEnv {
	t.Helper()
	pool := dbtest.Start(t)
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	rl := routing.NewReloader(func(ctx context.Context) (int64, []catalog.Route, error) { return catalog.LoadActive(ctx, pool) })
	if err := rl.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	reg := catalog.NewRegistry(pool, 1<<20)
	h := admin.NewHandler(admin.Deps{
		Tokens:   admin.Tokens{Admin: auditAdminTok, Readonly: auditReadonlyTok, Register: auditRegisterTok},
		Registry: reg, APIKeys: apikeys.NewStore(pool, rdb, log), Tables: rl, DB: pool,
		Audit: audit.NewStore(pool), MaxBodyBytes: 1 << 20, Log: log,
	})
	return auditEnv{h, pool, reg}
}

// send calls the admin API with a bearer token ("" = none) and a fixed request id.
func (e auditEnv) send(t *testing.T, token, reqID, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("X-Request-ID", reqID)
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

// mustSend is send that fails the test unless the status is want; it returns the JSON body.
func (e auditEnv) mustSend(t *testing.T, want int, reqID, method, path, body string) map[string]any {
	t.Helper()
	w := e.send(t, auditAdminTok, reqID, method, path, body)
	if w.Code != want {
		t.Fatalf("%s %s: %d %q", method, path, w.Code, w.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func (e auditEnv) page(t *testing.T, token, query string) audit.Page {
	t.Helper()
	w := e.send(t, token, "q", "GET", "/gateway/audit?"+query, "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /gateway/audit?%s: %d %q", query, w.Code, w.Body.String())
	}
	var p audit.Page
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// byRequestID returns the audit rows written for one request.
func (e auditEnv) byRequestID(t *testing.T, reqID string) []audit.Item {
	t.Helper()
	var items []audit.Item
	for _, it := range e.page(t, auditAdminTok, "limit=1000").Items {
		if it.RequestID == reqID {
			items = append(items, it)
		}
	}
	return items
}

// isNull tells whether a decoded JSON field was null or missing.
func isNull(m json.RawMessage) bool { return m == nil || string(m) == "null" }

// One test per action of §7.3: each accepted write leaves its row, with actor, target, result and
// request id, and no secret in before/after.
func TestCA_23_1_And_15_6_EveryActionIsAudited(t *testing.T) {
	e := newAuditEnv(t)
	ctx := context.Background()
	e.mustSend(t, 201, "req-register", "POST", "/gateway/register", `{"name":"orders","upstream_url":"http://orders:8000","auto_discover":false}`)
	route := e.mustSend(t, 201, "req-route-create", "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/orders/items"}`)
	routeID := route["id"].(string)
	e.mustSend(t, 200, "req-route-update", "PATCH", "/gateway/routes/"+routeID, `{"timeout_ms":1000}`)
	e.mustSend(t, 200, "req-weight", "PATCH", "/gateway/routes/"+routeID+"/weight", `{"weight":50}`)
	e.mustSend(t, 200, "req-rate", "PATCH", "/gateway/routes/"+routeID+"/rate-limit", `{"rate_limit_rpm":10}`)
	e.mustSend(t, 200, "req-upstreams", "PUT", "/gateway/routes/"+routeID+"/upstreams", `{"upstream_urls":["http://orders-2:8000"]}`)
	key := e.mustSend(t, 201, "req-key-create", "POST", "/gateway/apikeys", `{"name":"mobile"}`)
	keyID, secret := key["id"].(string), key["key"].(string)
	rotated := e.mustSend(t, 201, "req-key-rotate", "POST", "/gateway/apikeys/"+keyID+"/rotate", "")
	e.mustSend(t, 200, "req-key-revoke", "DELETE", "/gateway/apikeys/"+keyID, "")
	e.mustSend(t, 200, "req-route-delete", "DELETE", "/gateway/routes/"+routeID, "")
	e.mustSend(t, 200, "req-deactivate", "POST", "/gateway/services/orders/deactivate", "")
	e.mustSend(t, 201, "req-register-2", "POST", "/gateway/register", `{"name":"billing","upstream_url":"http://billing:8000","auto_discover":false}`)
	var billingID string
	if err := e.pool.QueryRow(ctx, `SELECT id FROM services WHERE name = 'billing'`).Scan(&billingID); err != nil {
		t.Fatal(err)
	}
	if ok, err := e.reg.HealthDeactivate(ctx, billingID, "req-health-off"); !ok || err != nil {
		t.Fatalf("HealthDeactivate: %v %v", ok, err)
	}
	if ok, err := e.reg.HealthActivate(ctx, billingID, "req-health-on"); !ok || err != nil {
		t.Fatalf("HealthActivate: %v %v", ok, err)
	}
	e.mustSend(t, 200, "req-service-delete", "DELETE", "/gateway/services/orders", "")

	cases := []struct{ reqID, actor, action, target string }{
		{"req-register", "admin", "service.register", "orders"},
		{"req-route-create", "admin", "route.create", routeID},
		{"req-route-update", "admin", "route.update", routeID},
		{"req-weight", "admin", "route.update_weight", routeID},
		{"req-rate", "admin", "route.update_rate_limit", routeID},
		{"req-upstreams", "admin", "route.replace_upstreams", routeID},
		{"req-key-create", "admin", "apikey.create", keyID},
		{"req-key-rotate", "admin", "apikey.rotate", keyID},
		{"req-key-revoke", "admin", "apikey.revoke", keyID},
		{"req-route-delete", "admin", "route.delete", routeID},
		{"req-deactivate", "admin", "service.deactivate", "orders"},
		{"req-health-off", "health-poller", "service.health_deactivate", "billing"},
		{"req-health-on", "health-poller", "service.health_activate", "billing"},
		{"req-service-delete", "admin", "service.delete", "orders"},
	}
	for _, c := range cases {
		t.Run(c.action, func(t *testing.T) {
			items := e.byRequestID(t, c.reqID)
			if len(items) != 1 {
				t.Fatalf("rows for %s = %+v", c.reqID, items)
			}
			it := items[0]
			if it.Actor != c.actor || it.Action != c.action || it.Target != c.target || it.Result != "ok" {
				t.Errorf("row = %+v, want %+v", it, c)
			}
			if isNull(it.Before) && isNull(it.After) {
				t.Errorf("row without before nor after: %+v", it)
			}
			for _, s := range []string{secret, rotated["key"].(string), apikeys.Hash(secret)} {
				if strings.Contains(string(it.Before)+string(it.After), s) {
					t.Errorf("secret in the audit row: %s %s", it.Before, it.After)
				}
			}
		})
	}
}

func TestCA_23_2_RejectedWritesAreAudited(t *testing.T) {
	e := newAuditEnv(t)
	e.mustSend(t, 201, "setup", "POST", "/gateway/register", `{"name":"orders","upstream_url":"http://orders:8000","auto_discover":false}`)
	routeID := e.mustSend(t, 201, "setup-2", "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/orders"}`)["id"].(string)
	// T-82 (H-63): the other two limits of RN-28 over HTTP too.
	e.mustSend(t, 201, "setup-3", "POST", "/gateway/register", `{"name":"billing","upstream_url":"http://billing:8000","auto_discover":false}`)
	e.mustSend(t, 200, "setup-4", "POST", "/gateway/services/billing/deactivate", "")
	spec := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"paths":{"/orders":{"get":{}}}}`))
	}))
	t.Cleanup(spec.Close)

	cases := []struct {
		name, token, method, path, body string
		status                          int
		actor, action, target           string
	}{
		{"401 without token", "", "PATCH", "/gateway/routes/" + routeID + "/weight", `{"weight":1}`, 401, "anonymous", "route.update_weight", routeID},
		{"401 unknown token", "not-a-token", "DELETE", "/gateway/services/orders", "", 401, "anonymous", "service.delete", "orders"},
		{"403 readonly", auditReadonlyTok, "POST", "/gateway/apikeys", `{"name":"x"}`, 403, "readonly", "apikey.create", ""},
		{"403 register", auditRegisterTok, "POST", "/gateway/services/orders/deactivate", "", 403, "register", "service.deactivate", "orders"},
		{"400 out of range", auditAdminTok, "PATCH", "/gateway/routes/" + routeID + "/weight", `{"weight":500}`, 400, "admin", "route.update_weight", routeID},
		{"400 bad body", auditRegisterTok, "POST", "/gateway/register", `{`, 400, "register", "service.register", ""},
		{"403 register: upstream_url change", auditRegisterTok, "POST", "/gateway/register", `{"name":"orders","upstream_url":"http://evil:1","auto_discover":false}`, 403, "register", "service.register", "orders"},
		{"403 register: manual deactivation", auditRegisterTok, "POST", "/gateway/register", `{"name":"billing","upstream_url":"http://billing:8000","auto_discover":false}`, 403, "register", "service.register", "billing"},
		{"403 register: new canary", auditRegisterTok, "POST", "/gateway/register", `{"name":"intruder","upstream_url":"` + spec.URL + `"}`, 403, "register", "service.register", "intruder"},
		{"403 register: health_path change", auditRegisterTok, "POST", "/gateway/register", `{"name":"orders","upstream_url":"http://orders:8000","health_path":"/nope","auto_discover":false}`, 403, "register", "service.register", "orders"},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reqID := fmt.Sprintf("denied-%d", i)
			if w := e.send(t, c.token, reqID, c.method, c.path, c.body); w.Code != c.status {
				t.Fatalf("status %d %q, want %d", w.Code, w.Body.String(), c.status)
			}
			items := e.byRequestID(t, reqID)
			if len(items) != 1 {
				t.Fatalf("rows = %+v", items)
			}
			it := items[0]
			if it.Actor != c.actor || it.Action != c.action || it.Target != c.target || it.Result != "denied" || !isNull(it.Before) || !isNull(it.After) {
				t.Errorf("row = %+v", it)
			}
		})
	}

	// Reads and paths that are no write endpoint are not audited (the other failed writes are, B-45).
	for i, c := range []struct{ token, method, path, body string }{
		{"", "GET", "/gateway/routes", ""},
		{auditRegisterTok, "GET", "/gateway/audit", ""},
		{"", "POST", "/gateway/nothing", ""},
	} {
		reqID := fmt.Sprintf("not-audited-%d", i)
		e.send(t, c.token, reqID, c.method, c.path, c.body)
		if items := e.byRequestID(t, reqID); len(items) != 0 {
			t.Errorf("%s %s audited: %+v", c.method, c.path, items)
		}
	}
}

// seed inserts rows at known instants: rows[i] is at base + i minutes, except that the last two share a time.
func seedAudit(t *testing.T, pool *pgxpool.Pool, base time.Time) {
	t.Helper()
	rows := []struct {
		min                   int
		actor, action, target string
	}{
		{0, "admin", "route.create", "r1"},
		{1, "readonly", "apikey.create", ""},
		{2, "admin", "route.update_weight", "r1"},
		{3, "anonymous", "service.delete", "orders"},
		{4, "admin", "service.delete", "orders"},
		{4, "register", "service.register", "orders"},
	}
	for i, r := range rows {
		// Fixed ids, so the tie at minute 4 has a known order: seed-5 (higher id) first.
		_, err := pool.Exec(context.Background(), `INSERT INTO audit_log (id, at, actor, action, target, result, request_id) VALUES ($1, $2, $3, $4, $5, 'ok', $6)`,
			fmt.Sprintf("00000000-0000-0000-0000-%012d", i), base.Add(time.Duration(r.min)*time.Minute), r.actor, r.action, r.target, fmt.Sprintf("seed-%d", i))
		if err != nil {
			t.Fatal(err)
		}
	}
}

func reqIDs(items []audit.Item) []string {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.RequestID
	}
	return ids
}

func TestCA_23_3_FiltersAndCursor(t *testing.T) {
	e := newAuditEnv(t)
	base := time.Date(2026, 10, 18, 10, 0, 0, 0, time.UTC)
	seedAudit(t, e.pool, base)
	at := func(minute int) string {
		return url.QueryEscape(base.Add(time.Duration(minute) * time.Minute).Format(time.RFC3339))
	}

	all := e.page(t, auditReadonlyTok, "")
	// Newest first; the tie at minute 4 goes by id, descending.
	if got := strings.Join(reqIDs(all.Items), ","); got != "seed-5,seed-4,seed-3,seed-2,seed-1,seed-0" || all.NextCursor != nil {
		t.Fatalf("all: %v next=%v", got, all.NextCursor)
	}
	if w := e.send(t, auditAdminTok, "q", "GET", "/gateway/audit?limit=1", ""); !strings.Contains(w.Body.String(), `"at":"2026-10-18T10:04:00Z"`) {
		t.Errorf("at is not ISO 8601 UTC: %s", w.Body.String())
	}

	cases := map[string][]string{
		"actor=admin":           {"seed-4", "seed-2", "seed-0"},
		"action=service.delete": {"seed-4", "seed-3"},
		"target=orders":         {"seed-5", "seed-4", "seed-3"},
		"from=" + at(3):         {"seed-5", "seed-4", "seed-3"},
		"to=" + at(1):           {"seed-1", "seed-0"},
		"from=" + at(1) + "&to=" + at(3) + "&actor=admin": {"seed-2"},
		"actor=nobody": {},
	}
	for q, want := range cases {
		got := reqIDs(e.page(t, auditAdminTok, q).Items)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}

	// Walking with limit=2 visits every row once, in order, and ends with next_cursor = null.
	var walked []string
	query := "limit=2"
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("cursor does not end")
		}
		p := e.page(t, auditAdminTok, query)
		walked = append(walked, reqIDs(p.Items)...)
		if p.NextCursor == nil {
			break
		}
		query = "limit=2&cursor=" + *p.NextCursor
	}
	if strings.Join(walked, ",") != strings.Join(reqIDs(all.Items), ",") {
		t.Errorf("walked %v, want %v", walked, reqIDs(all.Items))
	}
	// The cursor combines with filters.
	p := e.page(t, auditAdminTok, "target=orders&limit=1")
	p = e.page(t, auditAdminTok, "target=orders&limit=1&cursor="+*p.NextCursor)
	if len(p.Items) != 1 || p.Items[0].Target != "orders" || p.NextCursor == nil {
		t.Errorf("filtered second page: %+v", p)
	}
	// JSON shape: next_cursor is null on the last page, and items is [] when empty.
	w := e.send(t, auditAdminTok, "q", "GET", "/gateway/audit?actor=nobody", "")
	if w.Body.String() != `{"items":[],"next_cursor":null}`+"\n" {
		t.Errorf("empty page body = %q", w.Body.String())
	}
}

func TestCA_23_4_LimitAndBadQueries(t *testing.T) {
	e := newAuditEnv(t)
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO audit_log (at, actor, action, result, request_id)
		SELECT now() - make_interval(secs => g), 'admin', 'route.update', 'ok', 'bulk-' || g FROM generate_series(1, 1001) g`); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{"": 100, "limit=5000": 1000, "limit=1001": 1000, "limit=1000": 1000, "limit=7": 7} {
		p := e.page(t, auditAdminTok, q)
		if len(p.Items) != want || p.NextCursor == nil {
			t.Errorf("%q: %d items, next=%v; want %d and a cursor", q, len(p.Items), p.NextCursor, want)
		}
	}
	for q, msg := range map[string]string{
		"limit=abc":         "invalid limit",
		"limit=0":           "invalid limit",
		"limit=-1":          "invalid limit",
		"from=yesterday":    "invalid from",
		"to=2026-13-01":     "invalid to",
		"to=2026-10-18":     "invalid to",
		"cursor=%21%21":     "invalid cursor",
		"cursor=MTIzOmFiYw": "invalid cursor",
	} {
		w := e.send(t, auditAdminTok, "q", "GET", "/gateway/audit?"+q, "")
		if w.Code != http.StatusBadRequest || w.Body.String() != msg+"\n" {
			t.Errorf("%s: %d %q, want 400 %q", q, w.Code, w.Body.String(), msg)
		}
	}
}

func TestCA_23_5_RowsOutliveTheService(t *testing.T) {
	e := newAuditEnv(t)
	e.mustSend(t, 201, "a", "POST", "/gateway/register", `{"name":"orders","upstream_url":"http://orders:8000","auto_discover":false}`)
	e.mustSend(t, 200, "b", "DELETE", "/gateway/services/orders", "")
	got := e.page(t, auditAdminTok, "target=orders").Items
	if len(got) != 2 || got[0].Action != "service.delete" || got[1].Action != "service.register" {
		t.Errorf("rows after delete = %+v", got)
	}
}

// B-44 (H-38): a target past the btree limit of audit_log_target_idx (~2.7 kB) made the INSERT fail and
// left the write without a row (RN-14). It is cut to 128 characters, marked with "…".
func TestCA_23_1_LongTargetIsCutAndAudited(t *testing.T) {
	e := newAuditEnv(t)
	// Random, so that Postgres cannot compress it under the limit (3000 "a" would fit).
	b := make([]byte, 1500)
	_, _ = rand.Read(b)
	long := hex.EncodeToString(b)
	want := long[:128] + "…"
	for i, c := range []struct{ name, token string }{{"401 without token", ""}, {"403 readonly", auditReadonlyTok}} {
		t.Run(c.name, func(t *testing.T) {
			reqID := fmt.Sprintf("long-%d", i)
			if w := e.send(t, c.token, reqID, "DELETE", "/gateway/services/"+long, ""); w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
				t.Fatalf("status %d %q", w.Code, w.Body.String())
			}
			items := e.byRequestID(t, reqID)
			if len(items) != 1 || items[0].Target != want || items[0].Result != "denied" {
				t.Fatalf("%d rows; want one denied row with the target cut to 128 characters and …", len(items))
			}
		})
	}
}

// B-45 (H-38): a write that fails past authentication is audited too (RN-14): 4xx as denied, 5xx as error.
func TestCA_23_1_FailedWritesAreAudited(t *testing.T) {
	e := newAuditEnv(t)
	e.mustSend(t, 201, "setup", "POST", "/gateway/register", `{"name":"orders","upstream_url":"http://orders:8000","auto_discover":false}`)
	e.mustSend(t, 201, "setup-2", "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/r/{id}","allowed_methods":["GET"]}`)
	noSpec := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	t.Cleanup(noSpec.Close)
	missing := "00000000-0000-0000-0000-000000000000"
	cases := []struct {
		name, method, path, body string
		status                   int
		action, target, result   string
	}{
		{"404 route", "PATCH", "/gateway/routes/" + missing + "/weight", `{"weight":1}`, 404, "route.update_weight", missing, "denied"},
		{"404 service", "DELETE", "/gateway/services/ghost", "", 404, "service.delete", "ghost", "denied"},
		{"409 ambiguous", "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/r/{a}.{b}","allowed_methods":["GET"],"auth_type":"none"}`, 409, "route.create", "", "denied"},
		{"413 body", "POST", "/gateway/routes", `{"service_name":"` + strings.Repeat("x", 1<<20) + `"}`, 413, "route.create", "", "denied"},
		{"502 discovery", "POST", "/gateway/register", `{"name":"spec","upstream_url":"` + noSpec.URL + `"}`, 502, "service.register", "spec", "error"},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reqID := fmt.Sprintf("failed-%d", i)
			if w := e.send(t, auditAdminTok, reqID, c.method, c.path, c.body); w.Code != c.status {
				t.Fatalf("status %d %q, want %d", w.Code, w.Body.String(), c.status)
			}
			items := e.byRequestID(t, reqID)
			if len(items) != 1 {
				t.Fatalf("%d rows; want 1", len(items))
			}
			if it := items[0]; it.Actor != "admin" || it.Action != c.action || it.Target != c.target || it.Result != c.result || !isNull(it.Before) || !isNull(it.After) {
				t.Errorf("row = %+v", it)
			}
		})
	}
}

// B-45, S-04: the 500 of a failed table rebuild already has its row, turned to error: no second one.
func TestCA_18_9_RebuildFailureHasOneAuditRow(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	reg := catalog.NewRegistry(pool, 1<<20)
	f := false
	if _, err := reg.Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000", AutoDiscover: &f}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	rl := routing.NewReloader(func(ctx context.Context) (int64, []catalog.Route, error) { return catalog.LoadActive(ctx, pool) })
	if err := rl.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	h := admin.NewHandler(admin.Deps{
		Tokens: admin.Tokens{Admin: auditAdminTok}, Registry: reg, Tables: brokenReload{rl}, DB: pool,
		Audit: audit.NewStore(pool), MaxBodyBytes: 1 << 20, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	e := auditEnv{h: h, pool: pool, reg: reg}
	if w := e.send(t, auditAdminTok, "rebuild", "POST", "/gateway/routes", `{"service_name":"orders","path_pattern":"/orders"}`); w.Code != 500 {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	var rows int
	var result string
	if err := pool.QueryRow(ctx, `SELECT count(*), min(result) FROM audit_log WHERE request_id = 'rebuild'`).Scan(&rows, &result); err != nil || rows != 1 || result != "error" {
		t.Fatalf("%d rows, result %q (err %v); want the one turned to error", rows, result, err)
	}
}

// B-46 (H-127): Postgres keeps neither NUL nor invalid UTF-8 in text, so such a target made the INSERT
// fail: a client could try tokens with %00 in the path and leave no row (RN-14, CA-23.2). Controls and
// invalid bytes are stored as U+FFFD, and a service name that cannot be stored is not found (404).
func TestCA_23_1_UnstorableTargetIsAudited(t *testing.T) {
	e := newAuditEnv(t)
	long := strings.Repeat("ñ", 3000)
	cases := []struct {
		name, token, method, path, body string
		status                          int
		target, result                  string
	}{
		{"401 NUL", "", "DELETE", "/gateway/services/x%00y", "", 401, "x\uFFFDy", "denied"},
		{"401 0xFF", "", "DELETE", "/gateway/services/x%FFy", "", 401, "x\uFFFDy", "denied"},
		{"403 invalid UTF-8", auditReadonlyTok, "DELETE", "/gateway/services/x%C3%28", "", 403, "x\uFFFD(", "denied"},
		{"401 newline", "", "POST", "/gateway/services/a%0Aadmin/deactivate", "", 401, "a\uFFFDadmin", "denied"},
		{"400 register NUL name", auditRegisterTok, "POST", "/gateway/register", `{"name":"a\u0000b","upstream_url":"http://a:1"}`, 400, "a\uFFFDb", "denied"},
		{"404 admin NUL", auditAdminTok, "DELETE", "/gateway/services/x%00y", "", 404, "x\uFFFDy", "denied"},
		{"404 admin 0xFF", auditAdminTok, "DELETE", "/gateway/services/x%FFy", "", 404, "x\uFFFDy", "denied"},
		{"404 admin invalid UTF-8 deactivate", auditAdminTok, "POST", "/gateway/services/x%C3%28/deactivate", "", 404, "x\uFFFD(", "denied"},
		{"404 admin long", auditAdminTok, "DELETE", "/gateway/services/" + long, "", 404, strings.Repeat("ñ", 128) + "…", "denied"},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reqID := fmt.Sprintf("unstorable-%d", i)
			if w := e.send(t, c.token, reqID, c.method, c.path, c.body); w.Code != c.status {
				t.Fatalf("status %d %q, want %d", w.Code, w.Body.String(), c.status)
			}
			items := e.byRequestID(t, reqID)
			if len(items) != 1 {
				t.Fatalf("%d rows; want 1", len(items))
			}
			if items[0].Target != c.target || items[0].Result != c.result {
				t.Errorf("target %q, result %q; want %q, %q", items[0].Target, items[0].Result, c.target, c.result)
			}
		})
	}
}
