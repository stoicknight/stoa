// Package store opens the SQLite index and exposes generated queries.
// The database is a derived, disposable index over the vault files.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite"

	"github.com/pressly/goose/v3"

	"github.com/stoicknight/stoa/internal/store/dbx"
	"github.com/stoicknight/stoa/internal/store/migrations"
)

// Store wraps the sql handle and generated queries.
type Store struct {
	DB *sql.DB
	Q  *dbx.Queries
}

// schemaVersion is the current migration baseline (ADD-0003, pre-1.0:
// the baseline may move). Migration 00001 records it in the DB's
// user_version pragma; Open rebuilds an index that disagrees, so an
// index.db from an older baseline is deleted and rebuilt from the vault
// files. Bump it together with the PRAGMA in 00001_init.sql.
const schemaVersion = 1

// gooseMu serializes access to goose's process-global setup state.
var gooseMu sync.Mutex

// Open opens (creating if needed) the SQLite file and applies migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := openMigrated(ctx, path)
	if err != nil {
		return nil, err
	}
	uv, err := userVersion(ctx, db)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	if uv != schemaVersion {
		// Pre-1.0 baseline move (ADD-0003): no upgrade paths. Delete the
		// stale index — the vault files are the source of truth — and
		// rebuild from scratch.
		_ = db.Close()
		for _, p := range []string{path, path + "-wal", path + "-shm"} {
			if rerr := os.Remove(p); rerr != nil && !os.IsNotExist(rerr) {
				return nil, fmt.Errorf("remove stale index: %w", rerr)
			}
		}
		db, err = openMigrated(ctx, path)
		if err != nil {
			return nil, err
		}
	}
	return &Store{DB: db, Q: dbx.New(db)}, nil
}

// openMigrated opens the sqlite file and brings migrations up to date.
func openMigrated(ctx context.Context, path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve db path: %w", err)
	}
	// foreign_keys must be set per connection (SQLite default: off); the
	// _pragma DSN param applies it to every pooled connection, making the
	// ON DELETE CASCADE clauses in the schema actually work.
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", abs)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	gooseMu.Lock()
	defer gooseMu.Unlock()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("goose dialect: %w", err)
	}
	// Routine commands must not print goose's "no migrations to run" line;
	// migration failures still return as errors from UpContext (loud).
	goose.SetLogger(goose.NopLogger())
	if err := goose.UpContext(ctx, db, "."); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return db, nil
}

// userVersion reads the DB's user_version pragma (the schema baseline).
func userVersion(ctx context.Context, db *sql.DB) (int, error) {
	var uv int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&uv); err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	return uv, nil
}

// Close releases the sqlite handle.
func (s *Store) Close() error { return s.DB.Close() }
