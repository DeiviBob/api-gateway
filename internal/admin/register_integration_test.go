//go:build integration

package admin_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/deivi/api-gateway/internal/admin"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
	"github.com/deivi/api-gateway/internal/routing"
)

func TestCA_16_8_RegisterRebuildsTableBeforeAnswering(t *testing.T) {
	pool := dbtest.Start(t)
	ctx := context.Background()
	spec := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"paths":{"/items":{"get":{}}}}`)
	}))
	defer spec.Close()

	rl := routing.NewReloader(func(ctx context.Context) (int64, []catalog.Route, error) { return catalog.LoadActive(ctx, pool) })
	if err := rl.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	h := admin.NewHandler(admin.Deps{
		Tokens: admin.Tokens{Admin: "admin-token-0123456789abcdef"}, Registry: catalog.NewRegistry(pool, 1<<20),
		Tables: rl, DB: pool, MaxBodyBytes: 1 << 20, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	body := `{"name":"items","upstream_url":"` + spec.URL + `","public_prefix":"/api/items"}`
	r := httptest.NewRequestWithContext(ctx, "POST", "/gateway/register", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer admin-token-0123456789abcdef")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusCreated || w.Body.String() != `{"status":"registered","routes":1}`+"\n" {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	tbl := rl.Current()
	if route, ok := tbl.Lookup("GET", "", "/api/items/items"); tbl.Version != 1 || !ok || route.ServiceName != "items" {
		t.Errorf("table v%d, route %+v %v", tbl.Version, route, ok)
	}

	var actor string
	if err := pool.QueryRow(ctx, `SELECT actor FROM audit_log`).Scan(&actor); err != nil || actor != "admin" {
		t.Errorf("audit actor = %q, %v", actor, err)
	}

	r = httptest.NewRequestWithContext(ctx, "GET", "/readyz", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Errorf("readyz with real db: %d %q", w.Code, w.Body.String())
	}
}
