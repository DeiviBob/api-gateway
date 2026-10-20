package admin

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/routing"
)

// recAuditor keeps the rows trackWrite writes.
type recAuditor struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (a *recAuditor) Write(_ context.Context, e audit.Entry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
	return nil
}

func (a *recAuditor) Query(context.Context, audit.Filter) (audit.Page, error) {
	return audit.Page{}, nil
}

// B-46, H-137 and H-138: a write that fails with a 5xx is audited once, as error: a database failure
// (CA-18.9), the 503 before the first table, and not the rebuild failure of S-04, whose own row the
// registry turned to error (RN-14, CA-23.1).
func TestCA_23_1_ServerErrorsAreAuditedAsError(t *testing.T) {
	errConn := errors.New("connection refused")
	rows := func(action, target string) []audit.Entry {
		return []audit.Entry{{Actor: "admin", Action: action, Target: target, Result: audit.ResultError}}
	}
	cases := []struct {
		name, method, path, body string
		loaded                   bool
		regErr, tablesErr        error
		code                     int
		rows                     []audit.Entry
	}{
		{"500 database", "POST", "/gateway/routes", `{"service_name":"x","path_pattern":"/x"}`, true, errConn, nil, 500, rows("route.create", "")},
		{"500 database on a service", "DELETE", "/gateway/services/orders", "", true, errConn, nil, 500, rows("service.delete", "orders")},
		{"503 routes not loaded", "DELETE", "/gateway/services/orders", "", false, nil, nil, 503, rows("service.delete", "orders")},
		{"500 rebuild (S-04)", "POST", "/gateway/register", validBody, true, nil, errors.New("db down"), 500, nil},
		{"201", "POST", "/gateway/register", validBody, true, nil, nil, 201, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tables := &fakeTables{err: c.tablesErr}
			if c.loaded {
				tables.cur = routing.NewTable(1, nil)
			}
			reg := &fakeRegistry{err: c.regErr}
			a := &recAuditor{}
			h := NewHandler(Deps{
				Tokens: allTokens, Registry: reg, Tables: tables, DB: fakeDB{}, Audit: a, MaxBodyBytes: 1 << 10,
				Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
			})
			if w := call(h, c.method, c.path, "Bearer "+adminTok, c.body); w.Code != c.code {
				t.Fatalf("%d %q; want %d", w.Code, w.Body.String(), c.code)
			}
			if len(a.entries) != len(c.rows) {
				t.Fatalf("rows %+v; want %+v", a.entries, c.rows)
			}
			for i, want := range c.rows {
				got := a.entries[i]
				got.RequestID = ""
				if got.Actor != want.Actor || got.Action != want.Action || got.Target != want.Target || got.Result != want.Result {
					t.Errorf("row %+v; want %+v", got, want)
				}
			}
		})
	}
}
