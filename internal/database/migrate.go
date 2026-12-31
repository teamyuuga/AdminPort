package database

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// Migrate returns only operator-safe errors. Driver errors can contain the
// original connection string, and migration errors can include SQL values.
func Migrate(ctx context.Context, dsn string, files fs.FS) (int, error) {
	db, err := Open(ctx, dsn)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	return apply(ctx, db, files)
}

// Open verifies connectivity before handing a bounded pool to the caller.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("ADMINPORT_DATABASE_URL is required")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") ||
		strings.Trim(u.Path, "/") == "" || u.Fragment != "" {
		return nil, errors.New("invalid ADMINPORT_DATABASE_URL: specify a PostgreSQL URL and database")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid ADMINPORT_DATABASE_URL")
	}
	cfg.ConnectTimeout = 5 * time.Second
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, errors.New("database connection failed: check connectivity and credentials")
	}
	return db, nil
}

func apply(ctx context.Context, db *sql.DB, files fs.FS) (int, error) {
	// A session lock serializes concurrent deploys before version discovery.
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return 0, errors.New("cannot configure migration lock")
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, files,
		goose.WithSessionLocker(locker),
		goose.WithSlog(slog.New(slog.DiscardHandler)),
	)
	if err != nil {
		return 0, errors.New("cannot load embedded migrations")
	}
	results, err := provider.Up(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return 0, errors.New("migration interrupted: verify database version before retrying")
		}
		return 0, errors.New("migration failed: check schema ownership and migration history")
	}
	return len(results), nil
}
