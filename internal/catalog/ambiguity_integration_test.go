//go:build integration

package catalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
)

// wantAmbiguous checks a 409 of RN-29 that names the other route and changes nothing.
func wantAmbiguous(t *testing.T, before string, after func() string, err error, with string) {
	t.Helper()
	if !errors.Is(err, catalog.ErrConflict) || !strings.HasPrefix(err.Error(), "route is ambiguous with "+with) {
		t.Errorf("err = %v, want route is ambiguous with %s", err, with)
	}
	if got := after(); got != before {
		t.Error("the refused write changed something")
	}
}

func TestCA_18_11_AmbiguousRouteWithAnotherAuthChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	create := func(pattern string, auth catalog.AuthType, scopes []string, methods ...string) (catalog.Route, error) {
		in := newRoute("orders", pattern, methods...)
		in.AuthType, in.AuthScopes = auth, scopes
		route, _, err := r.CreateRoute(ctx, in, "admin", "r")
		return route, err
	}
	state := func() string { return snapshot(t, pool) }
	if _, err := create("/r/{id}", catalog.AuthJWT, nil, "GET"); err != nil {
		t.Fatal(err)
	}

	// H-68: /r/{a}.{b} takes every /r/x as /r/{id} does; the priority would choose the auth.
	before := state()
	_, err := create("/r/{a}.{b}", catalog.AuthNone, nil, "GET")
	wantAmbiguous(t, before, state, err, `"/r/{id}" of service "orders"`)
	// The same shape with another method set and other scopes: the weight would choose them (CA-02.1).
	before = state()
	_, err = create("/r/{q}", catalog.AuthJWT, []string{"read"}, "GET", "PUT")
	wantAmbiguous(t, before, state, err, `"/r/{id}" of service "orders"`)

	// No method in common, the same auth, or a pattern inside the other: accepted.
	for _, ok := range []struct {
		pattern string
		auth    catalog.AuthType
		method  string
	}{
		{"/r/{a}.{b}", catalog.AuthNone, "POST"},
		{"/r/{a}-{b}", catalog.AuthJWT, "GET"},
		{"/r/{id}.pdf", catalog.AuthNone, "GET"}, // CA-01.12: inside /r/{id}
		{"/r/me", catalog.AuthNone, "GET"},
	} {
		if _, err := create(ok.pattern, ok.auth, nil, ok.method); err != nil {
			t.Errorf("%s %s %s: %v", ok.method, ok.pattern, ok.auth, err)
		}
	}

	// PATCH: giving /r/{a}-{b} another auth makes it ambiguous with /r/{id} (and the other way).
	var id string
	if err := pool.QueryRow(ctx, `SELECT id FROM routes WHERE path_pattern = '/r/{a}-{b}'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	before = state()
	_, _, err = r.UpdateRoute(ctx, id, map[string]json.RawMessage{"auth_type": json.RawMessage(`"none"`)}, "admin", "r")
	if !errors.Is(err, catalog.ErrConflict) || !strings.HasPrefix(err.Error(), "route is ambiguous with ") {
		t.Errorf("PATCH: err = %v", err)
	}
	if got := state(); got != before {
		t.Error("the refused PATCH changed something")
	}
	// Methods compare without case, and an empty list takes every method.
	before = state()
	_, err = create("/r/{x}~{y}", catalog.AuthAPIKey, nil)
	wantAmbiguous(t, before, state, err, `"/r/`)
}

func TestCA_16_14_RegisterWithAnAmbiguousSpecChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	spec := newSpecServer(t, `{"paths":{"/r/{a}.{b}":{"get":{"x-gateway-auth":"none"}}}}`)
	r := catalog.NewRegistry(pool, 1<<20)
	registerBy(t, pool, "admin", catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL, PublicPrefix: ptr("/api"), AutoDiscover: ptr(false)})
	if _, _, err := r.CreateRoute(ctx, newRoute("orders", "/api/r/{id}", "GET"), "admin", "r"); err != nil {
		t.Fatal(err)
	}
	state := func() string { return snapshot(t, pool) }

	// With the service's own manual route, with either token.
	for _, actor := range []string{"admin", "register"} {
		before := state()
		err := registerAs(pool, actor, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL, AutoDiscover: ptr(true)})
		wantAmbiguous(t, before, state, err, `"/api/r/{id}" of service "orders"`)
	}
	// With another service's route under the same prefix, a canary RN-27 accepts.
	before := state()
	err := registerAs(pool, "admin", catalog.RegisterInput{Name: "orders-v2", UpstreamURL: spec.URL, PublicPrefix: ptr("/api"), AutoDiscover: ptr(true)})
	wantAmbiguous(t, before, state, err, `"/api/r/{id}" of service "orders"`)
	// The same spec with the auth of the manual route registers.
	spec.set(`{"paths":{"/r/{a}.{b}":{"get":{}}}}`)
	if err := registerAs(pool, "admin", catalog.RegisterInput{Name: "orders-v2", UpstreamURL: spec.URL, PublicPrefix: ptr("/api"), AutoDiscover: ptr(true)}); err != nil {
		t.Errorf("same auth: %v", err)
	}
}

func TestCA_17_9_OperationWithTheShapeOfAManualRouteIsSkipped(t *testing.T) {
	// H-70: the manual /svc/r/{id} (jwt) overrides the spec; /r/{x}/ (none) is the same pattern (CA-02.1).
	pool := dbtest.Start(t)
	ctx := context.Background()
	spec := newSpecServer(t, `{"paths":{"/r/{x}/":{"get":{"x-gateway-auth":"none"},"delete":{}},"/s":{"post":{}}}}`)
	r := catalog.NewRegistry(pool, 1<<20)
	registerBy(t, pool, "admin", catalog.RegisterInput{Name: "svc", UpstreamURL: spec.URL, PublicPrefix: ptr("/svc"), AutoDiscover: ptr(false)})
	manual, _, err := r.CreateRoute(ctx, newRoute("svc", "/svc/r/{id}", "GET", "PUT"), "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	res := syncRegister(t, r, catalog.RegisterInput{Name: "svc", UpstreamURL: spec.URL})
	got := routesByKey(t, pool)
	if want := []string{"DELETE /svc/r/{x}/", "GET,PUT /svc/r/{id}", "POST /svc/s"}; !slices.Equal(slices.Sorted(maps.Keys(got)), want) {
		t.Errorf("routes = %v, want %v", slices.Sorted(maps.Keys(got)), want)
	}
	if got["GET,PUT /svc/r/{id}"].ID != manual.ID {
		t.Error("the manual route changed")
	}
	if want := []string{`operation GET /r/{x}/ clashes with manual route GET,PUT /svc/r/{id}; not created`}; !slices.Equal(res.Warnings, want) {
		t.Errorf("warnings = %q", res.Warnings)
	}
}

func TestCA_17_9_HeadAndGetAreDifferentMethods(t *testing.T) {
	// B-37: HEAD counts as GET only for the auth (RN-29); with the same auth, a manual HEAD does not hide
	// the spec's get, nor a manual GET the spec's head.
	pool := dbtest.Start(t)
	ctx := context.Background()
	r := catalog.NewRegistry(pool, 1<<20)
	for _, c := range []struct{ name, manual, op string }{{"a", "HEAD", "get"}, {"b", "GET", "head"}} {
		spec := newSpecServer(t, `{"paths":{"/h":{"`+c.op+`":{}}}}`)
		registerBy(t, pool, "admin", catalog.RegisterInput{Name: c.name, UpstreamURL: spec.URL, PublicPrefix: ptr("/" + c.name), AutoDiscover: ptr(false)})
		if _, _, err := r.CreateRoute(ctx, newRoute(c.name, "/"+c.name+"/h", c.manual), "admin", "r"); err != nil {
			t.Fatal(err)
		}
		if res := syncRegister(t, r, catalog.RegisterInput{Name: c.name, UpstreamURL: spec.URL}); len(res.Warnings) != 0 {
			t.Errorf("%s: warnings = %q", c.name, res.Warnings)
		}
	}
	if got, want := slices.Sorted(maps.Keys(routesByKey(t, pool))), []string{"GET /a/h", "GET /b/h", "HEAD /a/h", "HEAD /b/h"}; !slices.Equal(got, want) {
		t.Errorf("routes = %v, want %v", got, want)
	}
	// With another auth, the head is not skipped as a clash: RN-29 refuses it (CA-16.14).
	spec := newSpecServer(t, `{"paths":{"/h":{"head":{"x-gateway-auth":"none"}}}}`)
	before := snapshot(t, pool)
	err := registerAs(pool, "admin", catalog.RegisterInput{Name: "b", UpstreamURL: spec.URL, AutoDiscover: ptr(true)})
	wantAmbiguous(t, before, func() string { return snapshot(t, pool) }, err, `"/b/h" of service "b"`)
}

func TestCA_17_7_DuplicatesStoredBeforeC08KeepOneRoute(t *testing.T) {
	// B-34 (H-80): two discovered routes of one pattern, stored before C-08. The spec keeps the one with its
	// very pattern or else the oldest, whatever their ids, with its pinned fields; the other is deleted
	// before the survivor takes the spec's pattern, which it may already hold.
	const low, high = "00000000-0000-0000-0000-000000000000", "ffffffff-ffff-ffff-ffff-ffffffffffff"
	cases := []struct {
		name, spec, keep, keepPattern string
		older                         string // id of the route created first
	}{
		{"the one with the spec's pattern", "/r/{oid}", high, "/svc/r/{oid}", low},
		{"the oldest", "/r/{x}", high, "/svc/r/{x}", high},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool := dbtest.Start(t)
			ctx := context.Background()
			spec := newSpecServer(t, `{"paths":{"`+c.spec+`":{"get":{}}}}`)
			r := catalog.NewRegistry(pool, 1<<20)
			in := catalog.RegisterInput{Name: "svc", UpstreamURL: spec.URL, PublicPrefix: ptr("/svc")}
			registerBy(t, pool, "admin", catalog.RegisterInput{Name: "svc", UpstreamURL: spec.URL, PublicPrefix: ptr("/svc"), AutoDiscover: ptr(false)})
			for id, pattern := range map[string]string{low: "/svc/r/{id}", high: "/svc/r/{oid}"} {
				created := "now()"
				if id == c.older {
					created = "now() - interval '1 day'"
				}
				_, err := pool.Exec(ctx, `INSERT INTO routes (id, service_id, source, path_pattern, upstream_url, upstream_urls,
					allowed_methods, rate_limit_rpm, pinned_fields, created_at)
					SELECT $1, id, 'openapi', $2, upstream_url, ARRAY[upstream_url], '{GET}', $3, $4, `+created+` FROM services`,
					id, pattern, map[string]int{low: 11, high: 77}[id], map[string][]string{low: {}, high: {"rate_limit_rpm"}}[id])
				if err != nil {
					t.Fatal(err)
				}
			}
			syncRegister(t, r, in)
			got := routesByKey(t, pool)
			if g, ok := got["GET "+c.keepPattern]; len(got) != 1 || !ok || g.ID != c.keep || g.RPM != 77 || !slices.Equal(g.Pinned, []string{"rate_limit_rpm"}) {
				t.Errorf("routes = %+v, want only %s with id %s and its pinned rate limit", got, c.keepPattern, c.keep)
			}
		})
	}
}

func TestCA_17_7_RenamedPlaceholderKeepsTheRoute(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	spec := newSpecServer(t, `{"paths":{"/r/{id}":{"get":{}}}}`)
	r := catalog.NewRegistry(pool, 1<<20)
	in := catalog.RegisterInput{Name: "svc", UpstreamURL: spec.URL, PublicPrefix: ptr("/svc")}
	syncRegister(t, r, in)
	route := routesByKey(t, pool)["GET /svc/r/{id}"]
	if _, err := r.SetRateLimit(ctx, route.ID, 77, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	spec.set(`{"paths":{"/r/{orderId}/":{"get":{}}}}`) // the same pattern (CA-02.1)
	syncRegister(t, r, in)
	got := routesByKey(t, pool)
	if g, ok := got["GET /svc/r/{orderId}/"]; len(got) != 1 || !ok || g.ID != route.ID || g.RPM != 77 || !slices.Contains(g.Pinned, "rate_limit_rpm") {
		t.Errorf("routes = %+v", got)
	}
}

func TestCA_18_11_HeadCountsAsGet(t *testing.T) {
	// H-81, C-09: a HEAD runs the GET handler upstream, so HEAD (none) beside GET (jwt) is a bypass.
	pool := dbtest.Start(t)
	ctx := context.Background()
	register(t, pool, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000"})
	r := catalog.NewRegistry(pool, 1<<20)
	create := func(pattern string, auth catalog.AuthType, methods ...string) (catalog.Route, error) {
		in := newRoute("orders", pattern, methods...)
		in.AuthType = auth
		route, _, err := r.CreateRoute(ctx, in, "admin", "r")
		return route, err
	}
	state := func() string { return snapshot(t, pool) }
	if _, err := create("/r/{id}", catalog.AuthJWT, "GET"); err != nil {
		t.Fatal(err)
	}

	before := state()
	_, err := create("/r/{id}", catalog.AuthNone, "HEAD")
	wantAmbiguous(t, before, state, err, `"/r/{id}" of service "orders"`)
	before = state()
	_, err = create("/r/{a}.{b}", catalog.AuthNone, "HEAD", "OPTIONS") // ambiguous pattern, HEAD in common
	wantAmbiguous(t, before, state, err, `"/r/{id}" of service "orders"`)

	// The same auth, or a method that is neither GET nor HEAD: accepted.
	for _, ok := range []struct {
		pattern string
		auth    catalog.AuthType
		method  string
	}{
		{"/r/{id}", catalog.AuthJWT, "HEAD"},
		{"/r/{a}.{b}", catalog.AuthNone, "OPTIONS"},
		{"/r/{x}-{y}", catalog.AuthNone, "POST"},
	} {
		if _, err := create(ok.pattern, ok.auth, ok.method); err != nil {
			t.Errorf("%s %s %s: %v", ok.method, ok.pattern, ok.auth, err)
		}
	}

	// PATCH: moving the POST route (none) to HEAD makes it share GET (jwt).
	var id string
	if err := pool.QueryRow(ctx, `SELECT id FROM routes WHERE path_pattern = '/r/{x}-{y}'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	before = state()
	_, _, err = r.UpdateRoute(ctx, id, map[string]json.RawMessage{"allowed_methods": json.RawMessage(`["HEAD"]`)}, "admin", "r")
	wantAmbiguous(t, before, state, err, `"/r/{id}" of service "orders"`)
}

func TestCA_16_14_RegisterWithHeadAndGetOfAnotherAuthChangesNothing(t *testing.T) {
	pool := dbtest.Start(t)
	spec := newSpecServer(t, `{"paths":{"/h":{"get":{},"head":{"x-gateway-auth":"none"}}}}`)
	registerBy(t, pool, "admin", catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL, PublicPrefix: ptr("/api"), AutoDiscover: ptr(false)})
	state := func() string { return snapshot(t, pool) }
	for _, actor := range []string{"admin", "register"} {
		before := state()
		err := registerAs(pool, actor, catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL, AutoDiscover: ptr(true)})
		wantAmbiguous(t, before, state, err, `"/api/h" of service "orders"`)
	}
	// get and head with the same auth, the usual OpenAPI shape, register.
	spec.set(`{"paths":{"/h":{"get":{},"head":{}}}}`)
	if err := registerAs(pool, "admin", catalog.RegisterInput{Name: "orders", UpstreamURL: spec.URL, AutoDiscover: ptr(true)}); err != nil {
		t.Errorf("same auth: %v", err)
	}
}
