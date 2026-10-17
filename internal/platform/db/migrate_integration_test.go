//go:build integration

package db_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/deivi/api-gateway/internal/platform/db"
)

func startPostgres(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	c, err := tcpostgres.Run(ctx, "postgres:18",
		tcpostgres.BasicWaitStrategies(),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("5432/tcp")),
	)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	return dsn
}

// schema dumps every column and index so two schemas can be compared.
func schema(t *testing.T, dsn string) []string {
	t.Helper()
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	rows, err := conn.QueryContext(context.Background(), `
		SELECT table_name || '.' || column_name || ' ' || data_type || ' ' || is_nullable || ' ' || coalesce(column_default, '')
		  FROM information_schema.columns
		 WHERE table_schema = 'public' AND table_name <> 'goose_db_version'
		UNION ALL
		SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename <> 'goose_db_version'
		UNION ALL
		SELECT conrelid::regclass || ' ' || pg_get_constraintdef(oid) FROM pg_constraint
		 WHERE connamespace = 'public'::regnamespace AND conrelid <> 'goose_db_version'::regclass`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func TestCA_26_3_MigrateUpDownUpKeepsSchema(t *testing.T) {
	ctx := context.Background()
	dsn := startPostgres(t)

	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	first := schema(t, dsn)
	if len(first) == 0 {
		t.Fatal("empty schema after Up")
	}
	if err := db.MigrateDown(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	if left := schema(t, dsn); len(left) != 0 {
		t.Fatalf("schema not empty after Down: %v", left)
	}
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	if second := schema(t, dsn); !slices.Equal(first, second) {
		t.Fatalf("schema differs after up-down-up:\nfirst:  %v\nsecond: %v", first, second)
	}
}

func TestCA_26_3_ConfigStateHasSingleRow(t *testing.T) {
	ctx := context.Background()
	dsn := startPostgres(t)
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.NewPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var n int
	var version int64
	if err := pool.QueryRow(ctx, `SELECT count(*), max(version) FROM config_state`).Scan(&n, &version); err != nil {
		t.Fatal(err)
	}
	if n != 1 || version != 0 {
		t.Fatalf("config_state: rows=%d version=%d, want 1 and 0", n, version)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO config_state (id, version) VALUES (2, 0)`); err == nil {
		t.Fatal("second config_state row accepted")
	}
}

func TestCA_26_4_ConcurrentMigratorsApplyOnce(t *testing.T) {
	ctx := context.Background()
	dsn := startPostgres(t)

	const instances = 4
	errs := make([]error, instances)
	var wg sync.WaitGroup
	for i := range instances {
		wg.Go(func() { errs[i] = db.Migrate(ctx, dsn) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("migrator %d: %v", i, err)
		}
	}

	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	var applied int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM goose_db_version WHERE version_id = 1 AND is_applied`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != 1 {
		t.Fatalf("migration 1 recorded %d times, want 1", applied)
	}
}

func TestCA_26_4_SecondMigratorWaitsForLock(t *testing.T) {
	ctx := context.Background()
	dsn := startPostgres(t)

	// Hold goose's advisory lock from another session; Migrate must block until it is released.
	holder, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()
	conn, err := holder.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, db.LockID); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- db.Migrate(ctx, dsn) }()
	select {
	case err := <-done:
		t.Fatalf("Migrate returned while the lock was held: %v", err)
	case <-time.After(1500 * time.Millisecond):
	}

	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, db.LockID); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Migrate did not finish after the lock was released")
	}
}

func TestInTxCommitsOnNilAndRollsBackOnError(t *testing.T) {
	ctx := context.Background()
	dsn := startPostgres(t)
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.NewPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	insert := func(name string, fail bool) error {
		return db.InTx(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `INSERT INTO services (name, upstream_url) VALUES ($1, 'http://x')`, name); err != nil {
				return err
			}
			if fail {
				return errBoom
			}
			return nil
		})
	}
	if err := insert("kept", false); err != nil {
		t.Fatal(err)
	}
	if err := insert("dropped", true); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	var names []string
	rows, err := pool.Query(ctx, `SELECT name FROM services`)
	if err != nil {
		t.Fatal(err)
	}
	if names, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(names, []string{"kept"}) {
		t.Fatalf("services = %v, want [kept]", names)
	}
}

var errBoom = errors.New("boom")
