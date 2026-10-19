package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// LockID is the advisory lock goose holds while migrating, so concurrent instances wait their turn (CA-26.4).
const LockID = lock.DefaultLockID

// Migrate applies every pending migration embedded in the binary.
func Migrate(ctx context.Context, dsn string) error {
	return run(dsn, func(p *goose.Provider) error {
		_, err := p.Up(ctx)
		return err
	})
}

// MigrateDown reverts every migration. It exists for the up-down-up test (CA-26.3); the app never calls it.
func MigrateDown(ctx context.Context, dsn string) error {
	return run(dsn, func(p *goose.Provider) error {
		_, err := p.DownTo(ctx, 0)
		return err
	})
}

func run(dsn string, fn func(*goose.Provider) error) error {
	// pgxpool parses the DSN so its own parameters (pool_max_conns…) do not reach Postgres as settings (B-31).
	pc, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("db: open for migrations: %w", err)
	}
	sqlDB := stdlib.OpenDB(*pc.ConnConfig)
	defer func() { _ = sqlDB.Close() }()

	fsys, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("db: embedded migrations: %w", err)
	}
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(1, 120)) // probe every 1 s, give up after 2 min
	if err != nil {
		return fmt.Errorf("db: migration locker: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, fsys, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("db: migration provider: %w", err)
	}
	if err := fn(p); err != nil {
		return fmt.Errorf("db: migrate: %w", err)
	}
	return nil
}
