package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/obs"
	"github.com/deivi/api-gateway/internal/routing"
)

type fakeRegistry struct {
	in         catalog.RegisterInput
	actor      string
	res        catalog.RegisterResult
	err        error
	calls      int
	afterSaved func() // runs once the change is "committed"
	marked     string // audit id passed to MarkAuditError
}

func (f *fakeRegistry) Register(_ context.Context, in catalog.RegisterInput, actor, _ string) (catalog.RegisterResult, error) {
	f.in, f.actor = in, actor
	f.calls++
	if f.afterSaved != nil {
		f.afterSaved()
	}
	return f.res, f.err
}

func (f *fakeRegistry) CreateRoute(_ context.Context, in catalog.RouteInput, actor, _ string) (catalog.Route, string, error) {
	f.actor = actor
	f.calls++
	return catalog.Route{ID: "r1", PathPattern: in.PathPattern}, "audit-r1", f.err
}

func (f *fakeRegistry) UpdateRoute(_ context.Context, id string, _ map[string]json.RawMessage, actor, _ string) (catalog.Route, string, error) {
	f.actor = actor
	f.calls++
	return catalog.Route{ID: id}, "audit-u1", f.err
}

func (f *fakeRegistry) DeleteRoute(_ context.Context, _, actor, _ string) (string, error) {
	f.actor = actor
	f.calls++
	return "audit-d1", f.err
}

func (f *fakeRegistry) SetWeight(_ context.Context, _ string, _ int, actor, _ string) (string, error) {
	f.actor = actor
	f.calls++
	return "audit-w1", f.err
}

func (f *fakeRegistry) SetRateLimit(_ context.Context, _ string, _ int, actor, _ string) (string, error) {
	f.actor = actor
	f.calls++
	return "audit-l1", f.err
}

func (f *fakeRegistry) ReplaceUpstreams(_ context.Context, _ string, _ []string, actor, _ string) (string, error) {
	f.actor = actor
	f.calls++
	return "audit-u2", f.err
}

func (f *fakeRegistry) DeleteService(_ context.Context, _, actor, _ string) (string, error) {
	f.actor = actor
	f.calls++
	return "audit-s1", f.err
}

func (f *fakeRegistry) DeactivateService(_ context.Context, _, actor, _ string) (string, error) {
	f.actor = actor
	f.calls++
	return "audit-s2", f.err
}

func (f *fakeRegistry) MarkAuditError(ctx context.Context, auditID string) error {
	if err := ctx.Err(); err != nil { // like a real transaction on an expired context
		return err
	}
	if _, ok := ctx.Deadline(); !ok { // without a limit, a database that hangs would hold the request forever
		return errors.New("MarkAuditError without a deadline")
	}
	f.marked = auditID
	return nil
}

type fakeTables struct {
	cur      *routing.Table
	reloads  int
	err      error
	block    bool   // Reload waits until its context ends, like a database that does not answer
	onReload func() // runs at the start of each Reload
}

func (f *fakeTables) Current() *routing.Table { return f.cur }

func (f *fakeTables) Reload(ctx context.Context) error {
	f.reloads++
	if f.onReload != nil {
		f.onReload()
	}
	if f.block {
		<-ctx.Done()
		return ctx.Err()
	}
	if f.err != nil {
		return f.err
	}
	if err := ctx.Err(); err != nil { // like a real query on a cancelled context
		return err
	}
	f.cur = routing.NewTable(int64(f.reloads+1), nil)
	return nil
}

type fakeDB struct {
	block bool          // Ping waits until its context ends
	delay time.Duration // Ping answers after delay, or fails if the deadline comes first
}

func (f fakeDB) Ping(ctx context.Context) error {
	if f.block {
		<-ctx.Done()
		return ctx.Err()
	}
	if d, ok := ctx.Deadline(); ok && time.Until(d) <= f.delay { // an answer at the deadline is too late
		<-ctx.Done()
		return ctx.Err()
	}
	time.Sleep(f.delay)
	return nil
}

const (
	adminTok    = "admin-token-0123456789abcdef"
	readonlyTok = "readonly-token-0123456789abcd"
	registerTok = "register-token-0123456789abcd"
)

type env struct {
	h      http.Handler
	reg    *fakeRegistry
	tables *fakeTables
}

func newEnv(t *testing.T, tokens Tokens, loaded bool) env {
	t.Helper()
	tables := &fakeTables{}
	if loaded {
		tables.cur = routing.NewTable(1, nil)
	}
	reg := &fakeRegistry{res: catalog.RegisterResult{Routes: 3, AuditID: "audit-1"}}
	h := NewHandler(Deps{
		Tokens: tokens, Registry: reg, Tables: tables, DB: fakeDB{}, MaxBodyBytes: 64,
		Metrics: obs.NewMetrics(func() (int64, int) { return 41, 0 }).Handler(),
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return env{h, reg, tables}
}

var allTokens = Tokens{Admin: adminTok, Readonly: readonlyTok, Register: registerTok}

func call(h http.Handler, method, path, auth, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const validBody = `{"name":"echo","upstream_url":"http://echo:1"}`

func TestCA_24_1_MissingMalformedOrUnknownToken(t *testing.T) {
	e := newEnv(t, allTokens, true)
	cases := map[string]string{
		"":                         "unauthorized: missing Authorization header\n",
		"Basic abc":                "unauthorized: expected 'Bearer <token>'\n",
		"Bearer":                   "unauthorized: expected 'Bearer <token>'\n",
		"Bearer ":                  "unauthorized: expected 'Bearer <token>'\n",
		"Bearer nope":              "unauthorized: invalid token\n",
		"Bearer " + adminTok + "x": "unauthorized: invalid token\n",
	}
	for auth, want := range cases {
		w := call(e.h, "POST", "/gateway/register", auth, validBody)
		if w.Code != http.StatusUnauthorized || w.Body.String() != want {
			t.Errorf("%q: %d %q", auth, w.Code, w.Body.String())
		}
	}
	if e.reg.calls != 0 {
		t.Error("register called without a valid token")
	}
	// The scheme is case-insensitive (RFC 9110 §11.1).
	if w := call(e.h, "POST", "/gateway/register", "bearer "+adminTok, validBody); w.Code != http.StatusCreated {
		t.Errorf("lower-case bearer: %d %q", w.Code, w.Body.String())
	}
}

// TestCA_24_2_To_24_4_RoleMatrix checks every role against reads, writes and register.
func TestCA_24_2_24_3_24_4_RoleMatrix(t *testing.T) {
	type req struct{ method, path string }
	register := req{"POST", "/gateway/register"}
	read := req{"GET", "/gateway/routes"}
	write := req{"DELETE", "/gateway/routes/x"}
	create := req{"POST", "/gateway/routes"}
	edit := req{"PATCH", "/gateway/routes/x"}
	metrics := req{"GET", "/metrics"}
	cases := []struct {
		token string
		r     req
		code  int // 0 = passes the role check (whatever the endpoint answers next)
		body  string
	}{
		{adminTok, register, http.StatusCreated, ""},
		{adminTok, read, 0, ""},
		{adminTok, write, 0, ""},
		{readonlyTok, read, 0, ""},
		{readonlyTok, metrics, 0, ""},
		{readonlyTok, write, 403, "forbidden: read-only token\n"},
		{readonlyTok, register, 403, "forbidden: read-only token\n"},
		{registerTok, register, http.StatusCreated, ""},
		{registerTok, read, 403, "forbidden: register-only token\n"},
		{registerTok, metrics, 403, "forbidden: register-only token\n"},
		{registerTok, write, 403, "forbidden: register-only token\n"},
		{registerTok, create, 403, "forbidden: register-only token\n"}, // T-75
		{registerTok, edit, 403, "forbidden: register-only token\n"},
		{readonlyTok, create, 403, "forbidden: read-only token\n"},
	}
	for _, c := range cases {
		e := newEnv(t, allTokens, true)
		w := call(e.h, c.r.method, c.r.path, "Bearer "+c.token, validBody)
		switch {
		case c.code == 0 && (w.Code == 401 || w.Code == 403):
			t.Errorf("%s %s %s: rejected with %d %q", c.token[:5], c.r.method, c.r.path, w.Code, w.Body.String())
		case c.code != 0 && (w.Code != c.code || (c.body != "" && w.Body.String() != c.body)):
			t.Errorf("%s %s %s: %d %q, want %d %q", c.token[:5], c.r.method, c.r.path, w.Code, w.Body.String(), c.code, c.body)
		}
	}
}

func TestCA_24_5_UnsetRolesDoNotExist(t *testing.T) {
	e := newEnv(t, Tokens{Admin: adminTok}, true)
	for _, auth := range []string{"Bearer " + readonlyTok, "Bearer " + registerTok} {
		if w := call(e.h, "GET", "/gateway/routes", auth, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("%q: %d", auth, w.Code)
		}
	}
}

func TestCA_24_6_TokenComparison(t *testing.T) {
	tok := allTokens
	for in, want := range map[string]role{
		adminTok: roleAdmin, readonlyTok: roleReadonly, registerTok: roleRegister,
		"": "", adminTok[:10]: "", strings.ToUpper(adminTok): "",
	} {
		if got, _ := tok.roleOf(in); got != want {
			t.Errorf("roleOf(%q) = %q, want %q", in, got, want)
		}
	}
	if got, ok := (Tokens{Admin: adminTok}).roleOf(""); ok || got != "" {
		t.Error("an empty token matched an unset role")
	}
}

func TestCA_24_7_BodyTooLarge(t *testing.T) {
	e := newEnv(t, allTokens, true)
	big := `{"name":"echo","upstream_url":"http://echo:1","version":"` + strings.Repeat("x", 100) + `"}`
	w := call(e.h, "POST", "/gateway/register", "Bearer "+adminTok, big)
	if w.Code != http.StatusRequestEntityTooLarge || w.Body.String() != "request body too large\n" {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
}

func TestCA_32_1_HealthzWithoutTokenOrTable(t *testing.T) {
	e := newEnv(t, allTokens, false)
	w := call(e.h, "GET", "/healthz", "", "")
	if w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
	// No dependency is checked: with a database that never answers it is still an immediate 200.
	synctest.Test(t, func(t *testing.T) {
		h := NewHandler(Deps{Tokens: allTokens, Registry: &fakeRegistry{}, Tables: &fakeTables{}, DB: fakeDB{block: true}})
		start := time.Now()
		if w := call(h, "GET", "/healthz", "", ""); w.Code != http.StatusOK || time.Since(start) != 0 {
			t.Errorf("healthz with a hanging db: %d after %v", w.Code, time.Since(start))
		}
	})
}

func TestCA_32_2_And_32_3_Readyz(t *testing.T) {
	e := newEnv(t, allTokens, false)
	if w := call(e.h, "GET", "/readyz", "", ""); w.Code != 503 || w.Body.String() != "routes not loaded\n" {
		t.Errorf("no table: %d %q", w.Code, w.Body.String())
	}
	e = newEnv(t, allTokens, true)
	if w := call(e.h, "GET", "/readyz", "", ""); w.Code != 200 {
		t.Errorf("ready: %d %q", w.Code, w.Body.String())
	}
	synctest.Test(t, func(t *testing.T) {
		h := NewHandler(Deps{
			Tokens: allTokens, Registry: &fakeRegistry{}, Tables: &fakeTables{cur: routing.NewTable(1, nil)},
			DB: fakeDB{block: true}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		})
		if w := call(h, "GET", "/readyz", "", ""); w.Code != 503 || w.Body.String() != "database unavailable\n" {
			t.Errorf("slow db: %d %q", w.Code, w.Body.String())
		}
	})
	// The database must answer in < 1 s (CA-32.3).
	for delay, want := range map[time.Duration]int{999 * time.Millisecond: 200, time.Second: 503} {
		synctest.Test(t, func(t *testing.T) {
			h := NewHandler(Deps{
				Tokens: allTokens, Registry: &fakeRegistry{}, Tables: &fakeTables{cur: routing.NewTable(1, nil)},
				DB: fakeDB{delay: delay}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
			})
			if w := call(h, "GET", "/readyz", "", ""); w.Code != want {
				t.Errorf("db answering in %v: %d %q, want %d", delay, w.Code, w.Body.String(), want)
			}
		})
	}
}

func TestCA_25_1_OnlyProbesAndMetricsBeforeTable(t *testing.T) {
	e := newEnv(t, allTokens, false)
	w := call(e.h, "POST", "/gateway/register", "Bearer "+adminTok, validBody)
	if w.Code != http.StatusServiceUnavailable || e.reg.calls != 0 {
		t.Errorf("register before table: %d %q (calls %d)", w.Code, w.Body.String(), e.reg.calls)
	}
	if w := call(e.h, "GET", "/metrics", "Bearer "+adminTok, ""); w.Code == http.StatusServiceUnavailable {
		t.Error("/metrics blocked before table")
	}
}

func TestCA_29_1_MetricsOnAdminPortByRole(t *testing.T) {
	e := newEnv(t, allTokens, true)
	for _, tok := range []string{adminTok, readonlyTok} {
		w := call(e.h, "GET", "/metrics", "Bearer "+tok, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "gateway_config_version 41") {
			t.Errorf("/metrics: %d %.80q", w.Code, w.Body.String())
		}
	}
	if w := call(e.h, "GET", "/metrics", "Bearer "+registerTok, ""); w.Code != http.StatusForbidden {
		t.Errorf("register token: %d", w.Code)
	}
	if w := call(e.h, "GET", "/metrics", "", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d", w.Code)
	}
}

func TestCA_16_1_And_16_8_RegisterReloadsBeforeResponding(t *testing.T) {
	e := newEnv(t, allTokens, true)
	w := httptest.NewRecorder()
	e.tables.onReload = func() {
		if w.Body.Len() != 0 {
			t.Errorf("responded before the reload: %q", w.Body.String())
		}
	}
	r := httptest.NewRequestWithContext(context.Background(), "POST", "/gateway/register", strings.NewReader(validBody))
	r.Header.Set("Authorization", "Bearer "+registerTok)
	e.h.ServeHTTP(w, r)
	if w.Code != http.StatusCreated || w.Body.String() != `{"status":"registered","routes":3}`+"\n" {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	if e.tables.reloads != 1 || e.reg.actor != "register" || e.reg.in.Name != "echo" {
		t.Errorf("reloads=%d actor=%q in=%+v", e.tables.reloads, e.reg.actor, e.reg.in)
	}
	if w.Header().Get("X-Request-ID") == "" {
		t.Error("no request id")
	}
}

func TestRegisterErrors(t *testing.T) {
	cases := []struct {
		name, body string
		err        error
		code       int
		msg        string
	}{
		{"bad json", `{"name":`, nil, 400, "invalid request body\n"},
		{"trailing data", validBody + `{}`, nil, 400, "invalid request body\n"},
		{"validation", validBody, validationErr("name and upstream_url are required"), 400, "name and upstream_url are required\n"},
		{"discovery", validBody, discoveryErr("openapi.json returned status 404"), 502, "registration failed: openapi.json returned status 404\n"},
		{"conflict", validBody, sentinelErr{`route conflicts with service "orders"`, catalog.ErrConflict}, 409, "route conflicts with service \"orders\"\n"},
		{"db", validBody, errors.New("connection refused to 10.0.0.1"), 500, "internal error\n"},
	}
	for _, c := range cases {
		e := newEnv(t, allTokens, true)
		e.reg.err = c.err
		w := call(e.h, "POST", "/gateway/register", "Bearer "+adminTok, c.body)
		if w.Code != c.code || w.Body.String() != c.msg {
			t.Errorf("%s: %d %q", c.name, w.Code, w.Body.String())
		}
		if e.tables.reloads != 0 {
			t.Errorf("%s: reloaded after a failed register", c.name)
		}
	}
	e := newEnv(t, allTokens, true)
	e.tables.err = errors.New("db down")
	if w := call(e.h, "POST", "/gateway/register", "Bearer "+adminTok, validBody); w.Code != 500 || w.Body.String() != "table rebuild failed\n" {
		t.Errorf("reload failure: %d %q", w.Code, w.Body.String())
	}
	if e.reg.marked != "audit-1" {
		t.Errorf("audit row not marked as error: %q", e.reg.marked)
	}
}

// B-18: the audit update runs on its own context, so a client that hangs up after the commit still
// gets its row marked as error when the rebuild fails (CA-23.1).
func TestCA_23_1_ClientCancelStillMarksAuditError(t *testing.T) {
	e := newEnv(t, allTokens, true)
	e.tables.err = errors.New("db down")
	ctx, cancel := context.WithCancel(context.Background())
	e.reg.afterSaved = cancel
	r := httptest.NewRequestWithContext(ctx, "POST", "/gateway/register", strings.NewReader(validBody))
	r.Header.Set("Authorization", "Bearer "+adminTok)
	e.h.ServeHTTP(httptest.NewRecorder(), r)
	if e.reg.marked != "audit-1" {
		t.Errorf("audit row not marked as error after the client left: %q", e.reg.marked)
	}
}

// B-18: a rebuild that runs out of its 5 s must still mark the audit row as error (CA-23.1).
func TestCA_23_1_ReloadTimeoutStillMarksAuditError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newEnv(t, allTokens, true)
		e.tables.block = true
		if w := call(e.h, "POST", "/gateway/register", "Bearer "+adminTok, validBody); w.Code != 500 || w.Body.String() != "table rebuild failed\n" {
			t.Errorf("reload timeout: %d %q", w.Code, w.Body.String())
		}
		if e.reg.marked != "audit-1" {
			t.Errorf("audit row not marked as error: %q", e.reg.marked)
		}
	})
}

func TestCA_18_RouteWriteErrors(t *testing.T) {
	cases := []struct {
		name, method, path string
		err                error
		code               int
		msg                string
	}{
		{"service not found", "POST", "/gateway/routes", sentinelErr{`service "x" not found`, catalog.ErrNotFound}, 404, "service \"x\" not found\n"},
		{"duplicate", "POST", "/gateway/routes", sentinelErr{"route already exists", catalog.ErrConflict}, 409, "route already exists\n"},
		{"invalid", "POST", "/gateway/routes", validationErr("invalid weight"), 400, "invalid weight\n"},
		{"db", "POST", "/gateway/routes", errors.New("connection refused"), 500, "internal error\n"},
		{"patch not editable", "PATCH", "/gateway/routes/" + routeID, validationErr(`field "id" is not editable`), 400, "field \"id\" is not editable\n"},
		{"patch conflict", "PATCH", "/gateway/routes/" + routeID, sentinelErr{"route already exists", catalog.ErrConflict}, 409, "route already exists\n"},
		{"patch not found", "PATCH", "/gateway/routes/" + routeID, sentinelErr{"route not found", catalog.ErrNotFound}, 404, "route not found\n"},
		{"route not found", "DELETE", "/gateway/routes/" + routeID, sentinelErr{"route not found", catalog.ErrNotFound}, 404, "route not found\n"},
		{"db on delete", "DELETE", "/gateway/routes/" + routeID, errors.New("connection refused"), 500, "internal error\n"},
		{"delete conflict", "DELETE", "/gateway/routes/" + routeID, sentinelErr{`route conflicts with service "y"`, catalog.ErrConflict}, 409, "route conflicts with service \"y\"\n"}, // B-19, T-75
	}
	for _, c := range cases {
		e := newEnv(t, allTokens, true)
		e.reg.err = c.err
		w := call(e.h, c.method, c.path, "Bearer "+adminTok, `{"service_name":"x","path_pattern":"/x"}`)
		if w.Code != c.code || w.Body.String() != c.msg || e.tables.reloads != 0 {
			t.Errorf("%s: %d %q (reloads %d)", c.name, w.Code, w.Body.String(), e.tables.reloads)
		}
	}
}

const routeID = "7f1d4fae-7dec-11d0-a765-00a0c91e6bf6"

func TestCA_18_8_MalformedIDIsNotFound(t *testing.T) {
	e := newEnv(t, allTokens, true)
	for _, method := range []string{"DELETE", "PATCH"} {
		w := call(e.h, method, "/gateway/routes/nope", "Bearer "+adminTok, "{}")
		if w.Code != 404 || w.Body.String() != "route not found\n" || e.reg.calls != 0 {
			t.Errorf("%s: %d %q (calls %d)", method, w.Code, w.Body.String(), e.reg.calls)
		}
	}
}

func TestCA_18_6_And_18_9_RouteWritesReload(t *testing.T) {
	e := newEnv(t, allTokens, true)
	if w := call(e.h, "DELETE", "/gateway/routes/"+routeID, "Bearer "+adminTok, ""); w.Code != 200 || w.Body.String() != `{"status":"deleted"}`+"\n" {
		t.Errorf("delete: %d %q", w.Code, w.Body.String())
	}
	if e.tables.reloads != 1 || e.reg.actor != "admin" {
		t.Errorf("reloads=%d actor=%q", e.tables.reloads, e.reg.actor)
	}
	e.tables.err = errors.New("db down")
	if w := call(e.h, "POST", "/gateway/routes", "Bearer "+adminTok, `{"service_name":"x","path_pattern":"/x"}`); w.Code != 500 || w.Body.String() != "table rebuild failed\n" {
		t.Errorf("rebuild failure: %d %q", w.Code, w.Body.String())
	}
	if e.reg.marked != "audit-r1" {
		t.Errorf("audit row not marked as error: %q", e.reg.marked)
	}
}

func TestCA_18_7_EmptyListIsAnArray(t *testing.T) {
	e := newEnv(t, allTokens, true)
	if w := call(e.h, "GET", "/gateway/routes", "Bearer "+readonlyTok, ""); w.Code != 200 || w.Body.String() != "[]\n" {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
}

// validationErr and discoveryErr build errors that match catalog's sentinels the way the catalog does.
type sentinelErr struct {
	msg      string
	sentinel error
}

func (e sentinelErr) Error() string        { return e.msg }
func (e sentinelErr) Is(target error) bool { return target == e.sentinel }

func validationErr(msg string) error { return sentinelErr{msg, catalog.ErrInvalid} }
func discoveryErr(reason string) error {
	return sentinelErr{"registration failed: " + reason, catalog.ErrDiscovery}
}

func TestCA_24_7_TooLargeAfterAValidValue(t *testing.T) {
	e := newEnv(t, allTokens, true)
	w := call(e.h, "POST", "/gateway/register", "Bearer "+adminTok, validBody+strings.Repeat(" ", 100))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
}

// B-12: once the change is committed, a client that hangs up must not leave the table stale.
func TestCA_25_2_ReloadSurvivesClientCancel(t *testing.T) {
	e := newEnv(t, allTokens, true)
	ctx, cancel := context.WithCancel(context.Background())
	e.reg.afterSaved = cancel
	r := httptest.NewRequestWithContext(ctx, "POST", "/gateway/register", strings.NewReader(validBody))
	r.Header.Set("Authorization", "Bearer "+adminTok)
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	if e.tables.cur.Version != 2 {
		t.Errorf("table not rebuilt after the client left: v%d, response %d %q", e.tables.cur.Version, w.Code, w.Body.String())
	}
}

func TestCA_17_9_RegisterLogsSkippedOperationsAsWarn(t *testing.T) {
	var logs bytes.Buffer
	reg := &fakeRegistry{res: catalog.RegisterResult{Routes: 1, Warnings: []string{"operation GET /a clashes with manual route GET /a; not created"}}}
	h := NewHandler(Deps{
		Tokens: allTokens, Registry: reg, Tables: &fakeTables{cur: routing.NewTable(1, nil)}, DB: fakeDB{}, MaxBodyBytes: 64,
		Log: slog.New(slog.NewJSONHandler(&logs, nil)),
	})
	if w := call(h, "POST", "/gateway/register", "Bearer "+registerTok, validBody); w.Code != 201 {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	var line struct{ Level, Msg, Service string }
	first, _, _ := bytes.Cut(logs.Bytes(), []byte("\n")) // the "admin write" line of CA-28.6 follows
	if err := json.Unmarshal(first, &line); err != nil || line.Level != "WARN" || line.Service != "echo" ||
		line.Msg != "register: operation GET /a clashes with manual route GET /a; not created" {
		t.Errorf("log = %s, %v", logs.String(), err)
	}
}

// CA-28.6: each accepted write logs one INFO line with its action, target and actor; a rejected one, a WARN.
func TestCA_28_6_AdminWritesAreLogged(t *testing.T) {
	var logs bytes.Buffer
	h := NewHandler(Deps{
		Tokens: allTokens, Registry: &fakeRegistry{res: catalog.RegisterResult{Routes: 1}}, Tables: &fakeTables{cur: routing.NewTable(1, nil)},
		DB: fakeDB{}, MaxBodyBytes: 1 << 10, Log: slog.New(slog.NewJSONHandler(&logs, nil)),
	})
	id := "0b9a4c2e-5f0e-4b8e-9c1d-2a3b4c5d6e7f"
	cases := []struct {
		method, path, auth, body, want string
	}{
		{
			"POST", "/gateway/register", "Bearer " + registerTok, validBody,
			`"level":"INFO","msg":"admin write","action":"service.register","target":"echo","actor":"register","status":201`,
		},
		{
			"POST", "/gateway/routes", "Bearer " + adminTok, `{"service_name":"echo","path_pattern":"/e"}`,
			`"msg":"admin write","action":"route.create","target":"r1","actor":"admin"`,
		},
		{
			"PATCH", "/gateway/routes/" + id + "/weight", "Bearer " + adminTok, `{"weight":5}`,
			`"msg":"admin write","action":"route.update_weight","target":"` + id + `","actor":"admin"`,
		},
		{
			"PATCH", "/gateway/routes/" + id + "/rate-limit", "Bearer " + adminTok, `{"rate_limit_rpm":5}`,
			`"action":"route.update_rate_limit","target":"` + id + `"`,
		},
		{
			"PUT", "/gateway/routes/" + id + "/upstreams", "Bearer " + adminTok, `{"upstream_urls":["http://a:1"]}`,
			`"action":"route.replace_upstreams","target":"` + id + `"`,
		},
		{"DELETE", "/gateway/services/echo", "Bearer " + adminTok, "", `"action":"service.delete","target":"echo"`},
		{"POST", "/gateway/services/echo/deactivate", "Bearer " + adminTok, "", `"action":"service.deactivate","target":"echo"`},
		{
			"PATCH", "/gateway/routes/" + id + "/weight", "Bearer " + readonlyTok, `{"weight":5}`,
			`"level":"WARN","msg":"admin write rejected","action":"route.update_weight","target":"` + id + `","actor":"readonly","status":403`,
		},
	}
	for _, c := range cases {
		logs.Reset()
		r := httptest.NewRequestWithContext(context.Background(), c.method, c.path, strings.NewReader(c.body))
		r.Header.Set("Authorization", c.auth)
		h.ServeHTTP(httptest.NewRecorder(), r)
		if !strings.Contains(logs.String(), c.want) || strings.Count(logs.String(), "admin write") != 1 {
			t.Errorf("%s %s: log %s\nwant %s", c.method, c.path, logs.String(), c.want)
		}
	}
}

func TestCA_32_3_ReadyzDuringShutdown(t *testing.T) {
	var down atomic.Bool
	h := NewHandler(Deps{Tokens: allTokens, Registry: &fakeRegistry{}, Tables: &fakeTables{cur: routing.NewTable(1, nil)}, DB: fakeDB{}, ShuttingDown: &down})
	if w := call(h, "GET", "/readyz", "", ""); w.Code != 200 {
		t.Fatalf("before: %d", w.Code)
	}
	down.Store(true)
	if w := call(h, "GET", "/readyz", "", ""); w.Code != 503 || w.Body.String() != "shutting down\n" {
		t.Errorf("during shutdown: %d %q", w.Code, w.Body.String())
	}
	if w := call(h, "GET", "/healthz", "", ""); w.Code != 200 {
		t.Errorf("healthz during shutdown: %d", w.Code)
	}
}
