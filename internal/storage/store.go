package storage

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaV1 string

//go:embed schema_v2.sql
var schemaV2 string

const (
	schemaVersion     = 2
	applicationID     = 0x53575245
	RevisionRetention = 256
	MaxRevision       = (1 << 53) - 1
	pageSizeBytes     = 4096
	maxDatabaseBytes  = 48 << 20
)

var (
	ErrRevision      = errors.New("configuration revision conflict")
	ErrUnknownCommit = errors.New("configuration commit outcome could not be established")
)

type Revision struct {
	ID        uint64    `json:"revision"`
	ChangedAt time.Time `json:"changed_at"`
	Action    string    `json:"action"`
	Resource  string    `json:"resource,omitempty"`
}

type Store struct {
	db *sql.DB
}

// Open takes exclusive ownership of a database until Close.
func Open(ctx context.Context, path string) (*Store, error) {
	file, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}
	if err := prepareFile(file); err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(file)}
	if runtime.GOOS == "windows" {
		if filepath.VolumeName(file) == "" || dsn.Path[0] == '/' {
			return nil, errors.New("database path must be on a local drive")
		}
		dsn.Path = "/" + dsn.Path
	}
	query := url.Values{
		"_pragma": {"busy_timeout(1000)", "foreign_keys(1)", "locking_mode(EXCLUSIVE)", "synchronous(FULL)", "wal_autocheckpoint(256)", "journal_size_limit(1048576)", "max_page_count(12288)", "trusted_schema(0)"},
		"_txlock": {"immediate"},
	}
	dsn.RawQuery = query.Encode()
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, fmt.Errorf("open SQLite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	store := &Store{db: db}
	if err := store.initialise(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return store, nil
}

func prepareFile(path string) error {
	dir, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("open database directory: %w", err)
	}
	if !dir.IsDir() || (runtime.GOOS != "windows" && dir.Mode().Perm()&0o077 != 0) {
		return errors.New("database must be in a private directory (mode 0700)")
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		info, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect SQLite sidecar %q: %w", suffix, err)
		}
		if !privateFile(info) {
			return fmt.Errorf("SQLite sidecar %q must be a private regular file (mode 0600)", suffix)
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err == nil {
		return file.Close()
	}
	if !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("create database file: %w", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect database file: %w", err)
	}
	if !privateFile(info) {
		return errors.New("database must be a private regular file (mode 0600)")
	}
	return nil
}

func privateFile(info os.FileInfo) bool {
	return info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0o077 == 0)
}

func (s *Store) initialise(ctx context.Context) error {
	version, err := checkDatabase(ctx, s.db)
	if err != nil {
		return err
	}
	if version > schemaVersion {
		return fmt.Errorf("unsupported SQLite schema version %d", version)
	}
	var mode string
	if err := s.db.QueryRowContext(ctx, "PRAGMA journal_mode = WAL").Scan(&mode); err != nil {
		return fmt.Errorf("enable SQLite WAL: %w", err)
	}
	if mode != "wal" {
		return errors.New("SQLite did not enable WAL")
	}
	var pageSize, pages int
	if err := s.db.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize); err != nil {
		return fmt.Errorf("read SQLite page size: %w", err)
	}
	if pageSize != pageSizeBytes {
		return errors.New("unexpected SQLite page size")
	}
	limit := maxDatabaseBytes / pageSize
	if err := s.db.QueryRowContext(ctx, fmt.Sprintf("PRAGMA max_page_count = %d", limit)).Scan(&pages); err != nil {
		return fmt.Errorf("set SQLite page limit: %w", err)
	}
	if pages > limit {
		return errors.New("SQLite file already exceeds the size limit")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration: %w", err)
	}
	defer tx.Rollback()
	version, err = checkDatabase(ctx, tx)
	if err != nil {
		return err
	}
	if version > 0 {
		for marker := 1; marker <= version; marker++ {
			var applied int
			if err := tx.QueryRowContext(ctx, "SELECT version FROM schema_migrations WHERE version = ?", marker).Scan(&applied); err != nil {
				return fmt.Errorf("verify migration record %d: %w", marker, err)
			}
		}
	}
	migrations := [...]string{schemaV1, schemaV2}
	for next := version + 1; next <= schemaVersion; next++ {
		if _, err := tx.ExecContext(ctx, migrations[next-1]); err != nil {
			return fmt.Errorf("apply migration %d: %w", next, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations VALUES (?, ?)", next, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return fmt.Errorf("record migration %d: %w", next, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d; PRAGMA application_id = %d", next, applicationID)); err != nil {
			return fmt.Errorf("set schema version and application identifier: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	return nil
}

func checkDatabase(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (int, error) {
	var app, version int
	if err := db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&app); err != nil {
		return 0, fmt.Errorf("read SQLite application identifier: %w", err)
	}
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("read SQLite schema version: %w", err)
	}
	if app == applicationID && version > 0 {
		return version, nil
	}
	if app != 0 || version != 0 {
		return 0, errors.New("database is not a Stresswire database")
	}
	var objects int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'").Scan(&objects); err != nil {
		return 0, fmt.Errorf("check whether SQLite database is empty: %w", err)
	}
	if objects != 0 {
		return 0, errors.New("cannot initialise a non-empty database belonging to another application")
	}
	return 0, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// Commit replaces the current catalog and records one revision in one transaction.
func (s *Store) Commit(ctx context.Context, expected uint64, doc config.Document, rev Revision) error {
	if expected >= MaxRevision || rev.ID != expected+1 {
		return ErrRevision
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin configuration write: %w", err)
	}
	defer tx.Rollback()
	var current uint64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(id), 0) FROM revisions").Scan(&current); err != nil {
		return fmt.Errorf("read persisted revision: %w", err)
	}
	if current != expected {
		return ErrRevision
	}
	if err := replaceCatalog(ctx, tx, doc); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO revisions VALUES (?, ?, ?, ?)", rev.ID, rev.ChangedAt.Format(time.RFC3339Nano), rev.Action, rev.Resource); err != nil {
		return fmt.Errorf("record revision: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM revisions WHERE id <= ? - ?", rev.ID, RevisionRetention); err != nil {
		return fmt.Errorf("prune revision history: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return s.confirmCommit(expected, rev.ID, err)
	}
	return nil
}

func (s *Store) confirmCommit(expected, next uint64, commitErr error) error {
	// SQLite can report a failed COMMIT after a storage or cancellation error.
	// Resolve the outcome against the authoritative database while the writer
	// still owns the mutation slot, even if the request context expired.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// Begin a new transaction before reading. If the driver could not clean
	// up the failed transaction, reading on that connection could otherwise
	// see a revision that was never committed.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnknownCommit, errors.Join(commitErr, err))
	}
	var persisted uint64
	readErr := tx.QueryRowContext(ctx, "SELECT coalesce(max(id), 0) FROM revisions").Scan(&persisted)
	if err := errors.Join(readErr, tx.Rollback()); err != nil {
		return fmt.Errorf("%w: %w", ErrUnknownCommit, errors.Join(commitErr, err))
	}
	switch persisted {
	case next:
		return nil
	case expected:
		return fmt.Errorf("commit configuration: %w", commitErr)
	default:
		return fmt.Errorf("%w: unexpected persisted revision %d", ErrUnknownCommit, persisted)
	}
}

func replaceCatalog(ctx context.Context, tx *sql.Tx, doc config.Document) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM scenarios; DELETE FROM services;"); err != nil {
		return fmt.Errorf("clear previous catalog: %w", err)
	}
	for i, service := range doc.Services {
		if _, err := tx.ExecContext(ctx, "INSERT INTO services VALUES (?, ?, ?, ?, ?)", service.Name, i, service.Route, service.Upstream, service.Timeout); err != nil {
			return fmt.Errorf("store service: %w", err)
		}
	}
	for i, scenario := range doc.Scenarios {
		if _, err := tx.ExecContext(ctx, "INSERT INTO scenarios VALUES (?, ?, ?, ?, ?)", scenario.Name, i, scenario.Service, scenario.Enabled, scenario.Seed); err != nil {
			return fmt.Errorf("store scenario: %w", err)
		}
		for j, rule := range scenario.Rules {
			fault, err := json.Marshal(rule.Fault, config.JSONOptions())
			if err != nil {
				return fmt.Errorf("encode fault rule: %w", err)
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO fault_rules VALUES (?, ?, ?, ?, ?)", scenario.Name, j, rule.Match.Method, rule.Match.Path, string(fault)); err != nil {
				return fmt.Errorf("store fault rule: %w", err)
			}
		}
	}
	return nil
}
