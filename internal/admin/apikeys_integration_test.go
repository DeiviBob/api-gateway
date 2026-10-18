//go:build integration

package admin_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/deivi/api-gateway/internal/admin"
	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/platform/db/dbtest"
	"github.com/deivi/api-gateway/internal/routing"
)

type keysEnv struct {
	h         http.Handler
	pool      *pgxpool.Pool
	cache     *miniredis.Miniredis
	store     *apikeys.Store
	serviceID string
	now       time.Time
}

func newKeysEnv(t *testing.T) *keysEnv {
	t.Helper()
	pool := dbtest.Start(t)
	ctx := context.Background()
	off := false
	if _, err := catalog.NewRegistry(pool, 1<<20).Register(ctx, catalog.RegisterInput{Name: "orders", UpstreamURL: "http://orders:8000", AutoDiscover: &off}, "admin", "r"); err != nil {
		t.Fatal(err)
	}
	e := &keysEnv{pool: pool, cache: miniredis.RunT(t), now: time.Now().UTC().Truncate(time.Second)}
	if err := pool.QueryRow(ctx, `SELECT id FROM services WHERE name = 'orders'`).Scan(&e.serviceID); err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: e.cache.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.store = apikeys.NewStore(pool, rdb, log)
	e.store.Now = func() time.Time { return e.now }
	rl := routing.NewReloader(func(ctx context.Context) (int64, []catalog.Route, error) { return catalog.LoadActive(ctx, pool) })
	if err := rl.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	e.h = admin.NewHandler(admin.Deps{
		Tokens: admin.Tokens{Admin: "admin-token-0123456789abcdef"}, Registry: catalog.NewRegistry(pool, 1<<20), Tables: rl, DB: pool,
		APIKeys: e.store, MaxBodyBytes: 1 << 20, Log: log,
	})
	return e
}

func (e *keysEnv) create(t *testing.T, body string) (id, key string) {
	t.Helper()
	w := do(e.h, "POST", "/gateway/apikeys", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create %s: %d %q", body, w.Code, w.Body.String())
	}
	var out struct{ ID, Key, Warning string }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.ID, out.Key
}

var keyFormat = regexp.MustCompile(`^gw_[0-9a-f]{64}$`)

func TestCA_21_1_CreateShowsKeyOnceAndStoresHash(t *testing.T) {
	e := newKeysEnv(t)
	w := do(e.h, "POST", "/gateway/apikeys", `{"name":"partner-acme","service_id":"`+e.serviceID+`","scopes":["read:orders"],"rate_limit_rpm":1000,"expires_at":"2099-10-17T00:00:00Z"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	var out map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 || out["id"] == "" || !keyFormat.MatchString(out["key"]) || out["warning"] != "Store this key now. It will never be shown again." {
		t.Fatalf("body = %v", out)
	}
	sum := sha256.Sum256([]byte(out["key"]))
	var hash, row string
	if err := e.pool.QueryRow(context.Background(), `SELECT key_hash, to_jsonb(k)::text FROM api_keys k WHERE id = $1`, out["id"]).Scan(&hash, &row); err != nil {
		t.Fatal(err)
	}
	if hash != hex.EncodeToString(sum[:]) || strings.Contains(row, out["key"]) || strings.Contains(row, out["key"][3:]) {
		t.Errorf("stored row %s", row)
	}
	var audit string
	if err := e.pool.QueryRow(context.Background(), `SELECT to_jsonb(a)::text FROM audit_log a WHERE action = 'apikey.create' AND target = $1 AND result = 'ok'`, out["id"]).Scan(&audit); err != nil {
		t.Fatalf("audit row: %v", err)
	}
	if strings.Contains(audit, out["key"][3:]) || strings.Contains(audit, hash) || !strings.Contains(audit, "partner-acme") {
		t.Errorf("audit leaks a secret or misses the key: %s", audit)
	}
}

func TestCA_21_2_InvalidInput(t *testing.T) {
	e := newKeysEnv(t)
	past := e.now.Add(-time.Second).Format(time.RFC3339)
	for _, body := range []string{
		`{}`,
		`{"name":"  "}`,
		`{"name":"a","service_id":"9b2f6c1e-0000-4000-8000-000000000000"}`,
		`{"name":"a","service_id":"not-a-uuid"}`,
		`{"name":"a","expires_at":"` + past + `"}`,
		`{"name":"a","expires_at":"` + e.now.Format(time.RFC3339) + `"}`,
		`{"name":"a","rate_limit_rpm":-1}`,
		`{"name":"a","scopes":["read",""]}`,
		`{"name":"a","expires_at":"tomorrow"}`,
	} {
		if w := do(e.h, "POST", "/gateway/apikeys", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %q", body, w.Code, w.Body.String())
		}
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM api_keys`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d keys stored after rejected creates (%v)", n, err)
	}
	// The minimal body is fine: no service, no scopes, no limit, no expiry.
	if w := do(e.h, "POST", "/gateway/apikeys", `{"name":"script"}`); w.Code != http.StatusCreated {
		t.Errorf("minimal body: %d %q", w.Code, w.Body.String())
	}
}

func TestCA_21_3_ListNewestFirstWithoutSecrets(t *testing.T) {
	e := newKeysEnv(t)
	if w := do(e.h, "GET", "/gateway/apikeys", ""); w.Code != 200 || w.Body.String() != "[]\n" {
		t.Errorf("empty list: %d %q", w.Code, w.Body.String())
	}
	first, k1 := e.create(t, `{"name":"first"}`)
	second, _ := e.create(t, `{"name":"second","service_id":"`+e.serviceID+`","scopes":["a"],"rate_limit_rpm":5,"expires_at":"2099-01-01T00:00:00Z"}`)
	w := do(e.h, "GET", "/gateway/apikeys", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), k1[3:]) || strings.Contains(w.Body.String(), "hash") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var list []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0]["id"] != second || list[1]["id"] != first {
		t.Fatalf("order: %v", list)
	}
	wantFields := []string{"id", "name", "service_id", "scopes", "rate_limit_rpm", "is_active", "expires_at", "rotated_from", "created_at", "last_used_at"}
	if len(list[0]) != len(wantFields) {
		t.Errorf("fields = %v", list[0])
	}
	for _, f := range wantFields {
		if _, ok := list[0][f]; !ok {
			t.Errorf("missing %s", f)
		}
	}
	s := list[0]
	if s["service_id"] != e.serviceID || s["rate_limit_rpm"] != 5.0 || s["is_active"] != true || s["expires_at"] != "2099-01-01T00:00:00Z" ||
		s["rotated_from"] != nil || s["last_used_at"] != nil || !strings.HasSuffix(s["created_at"].(string), "Z") {
		t.Errorf("second = %v", s)
	}
	if scopes, _ := list[1]["scopes"].([]any); scopes == nil || len(scopes) != 0 || list[1]["service_id"] != nil {
		t.Errorf("first = %v", list[1])
	}
}

func TestCA_21_4_RevokeKeepsRowAndClearsCache(t *testing.T) {
	e := newKeysEnv(t)
	id, key := e.create(t, `{"name":"partner"}`)
	cacheKey := apikeys.CacheKey(apikeys.Hash(key))
	if err := e.cache.Set(cacheKey, `{"found":true}`); err != nil {
		t.Fatal(err)
	}
	w := do(e.h, "DELETE", "/gateway/apikeys/"+id, "")
	if w.Code != 200 || w.Body.String() != "{\"status\":\"revoked\"}\n" {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	var active bool
	if err := e.pool.QueryRow(context.Background(), `SELECT is_active FROM api_keys WHERE id = $1`, id).Scan(&active); err != nil || active {
		t.Errorf("is_active = %v (%v)", active, err)
	}
	if e.cache.Exists(cacheKey) {
		t.Error("cache entry survived the revocation")
	}
	var audits int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action = 'apikey.revoke' AND target = $1`, id).Scan(&audits); err != nil || audits != 1 {
		t.Errorf("%d revoke audit rows (%v)", audits, err)
	}
	for _, missing := range []string{"9b2f6c1e-0000-4000-8000-000000000000", "nope"} {
		if w := do(e.h, "DELETE", "/gateway/apikeys/"+missing, ""); w.Code != 404 || w.Body.String() != "api key not found\n" {
			t.Errorf("%s: %d %q", missing, w.Code, w.Body.String())
		}
	}
}

// A revocation with Redis down still revokes: the key is gone from the database, the error is logged.
func TestCA_21_4_RevokeWithRedisDown(t *testing.T) {
	e := newKeysEnv(t)
	id, _ := e.create(t, `{"name":"partner"}`)
	e.cache.Close()
	if w := do(e.h, "DELETE", "/gateway/apikeys/"+id, ""); w.Code != 200 {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
}

type keyRow struct {
	Name        string
	ServiceID   *string
	Scopes      []string
	RPM         int
	Active      bool
	ExpiresAt   *time.Time
	RotatedFrom *string
	Hash        string
}

func (e *keysEnv) row(t *testing.T, id string) keyRow {
	t.Helper()
	var k keyRow
	err := e.pool.QueryRow(context.Background(), `SELECT name, service_id, scopes, rate_limit_rpm, is_active, expires_at, rotated_from, key_hash
		FROM api_keys WHERE id = $1`, id).Scan(&k.Name, &k.ServiceID, &k.Scopes, &k.RPM, &k.Active, &k.ExpiresAt, &k.RotatedFrom, &k.Hash)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestCA_22_1_2_RotateCopiesAndExpiresTheOldKey(t *testing.T) {
	e := newKeysEnv(t)
	oldID, oldKey := e.create(t, `{"name":"partner","service_id":"`+e.serviceID+`","scopes":["read"],"rate_limit_rpm":9,"expires_at":"2099-01-01T00:00:00Z"}`)
	cacheKey := apikeys.CacheKey(apikeys.Hash(oldKey))
	if err := e.cache.Set(cacheKey, `{"found":true}`); err != nil {
		t.Fatal(err)
	}
	w := do(e.h, "POST", "/gateway/apikeys/"+oldID+"/rotate", "") // no body: the default grace
	if w.Code != http.StatusCreated {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	var out map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 || out["id"] == oldID || !keyFormat.MatchString(out["key"]) || out["key"] == oldKey || out["warning"] != apikeys.Warning {
		t.Fatalf("body = %v", out)
	}
	old, rotated := e.row(t, oldID), e.row(t, out["id"])
	if rotated.Name != "partner" || *rotated.ServiceID != e.serviceID || len(rotated.Scopes) != 1 || rotated.RPM != 9 || !rotated.Active ||
		!rotated.ExpiresAt.Equal(time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)) || *rotated.RotatedFrom != oldID || rotated.Hash != apikeys.Hash(out["key"]) {
		t.Errorf("new key = %+v", rotated)
	}
	if want := e.now.Add(86400 * time.Second); !old.Active || !old.ExpiresAt.Equal(want) {
		t.Errorf("old key = %+v, want expires_at %v", old, want)
	}
	if e.cache.Exists(cacheKey) {
		t.Error("old key's cache entry survived the rotation")
	}
	var audits int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action = 'apikey.rotate' AND target = $1 AND after::text NOT LIKE '%'||$2||'%'`, oldID, rotated.Hash).Scan(&audits); err != nil || audits != 1 {
		t.Errorf("%d rotate audit rows without the hash (%v)", audits, err)
	}
}

func TestCA_22_2_GraceNeverExtendsAnEarlierExpiry(t *testing.T) {
	e := newKeysEnv(t)
	soon := e.now.Add(30 * time.Second)
	oldID, _ := e.create(t, `{"name":"partner","expires_at":"`+soon.Format(time.RFC3339)+`"}`)
	if w := do(e.h, "POST", "/gateway/apikeys/"+oldID+"/rotate", `{"grace_seconds":3600}`); w.Code != http.StatusCreated {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	if old := e.row(t, oldID); !old.ExpiresAt.Equal(soon) {
		t.Errorf("expires_at = %v, want it kept at %v", old.ExpiresAt, soon)
	}
	laterID, _ := e.create(t, `{"name":"other","expires_at":"2099-01-01T00:00:00Z"}`)
	if w := do(e.h, "POST", "/gateway/apikeys/"+laterID+"/rotate", `{"grace_seconds":60}`); w.Code != http.StatusCreated {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	if later := e.row(t, laterID); !later.ExpiresAt.Equal(e.now.Add(time.Minute)) {
		t.Errorf("expires_at = %v, want now + 60 s", later.ExpiresAt)
	}
}

func TestCA_22_3_RotateRevokedOrMissing(t *testing.T) {
	e := newKeysEnv(t)
	id, _ := e.create(t, `{"name":"partner"}`)
	if w := do(e.h, "DELETE", "/gateway/apikeys/"+id, ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	for _, target := range []string{id, "9b2f6c1e-0000-4000-8000-000000000000", "nope"} {
		if w := do(e.h, "POST", "/gateway/apikeys/"+target+"/rotate", ""); w.Code != 404 || w.Body.String() != "api key not found\n" {
			t.Errorf("%s: %d %q", target, w.Code, w.Body.String())
		}
	}
	for _, body := range []string{`{"grace_seconds":-1}`, `{"grace_seconds":"x"}`, `[`} {
		other, _ := e.create(t, `{"name":"x"}`)
		if w := do(e.h, "POST", "/gateway/apikeys/"+other+"/rotate", body); w.Code != 400 {
			t.Errorf("%s: %d %q", body, w.Code, w.Body.String())
		}
	}
}
