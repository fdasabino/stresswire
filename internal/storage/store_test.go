package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
)

func privateDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func openTestStore(t *testing.T, path string) *Store {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestMigrateCommitAndRecover(t *testing.T) {
	name := "catalog with ? and #.sqlite"
	if runtime.GOOS == "windows" {
		// Windows forbids '?' in filenames. Exercise URI escaping and literal percent encoding.
		name = "catalog with %23 and #.sqlite"
	}
	path := filepath.Join(privateDir(t), name)
	store := openTestStore(t, path)
	for sql, want := range map[string]string{
		"PRAGMA foreign_keys":                    "1",
		"PRAGMA journal_mode":                    "wal",
		"PRAGMA locking_mode":                    "exclusive",
		"PRAGMA busy_timeout":                    "1000",
		"PRAGMA synchronous":                     "2",
		"PRAGMA max_page_count":                  "12288",
		"SELECT count(*) FROM schema_migrations": "2",
	} {
		var got string
		if err := store.db.QueryRowContext(t.Context(), sql).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %q, err=%v, want %q", sql, got, err, want)
		}
	}
	doc, err := config.ParseDocument(strings.NewReader(`
services:
- {name: bank, route: /bank, upstream: 'http://localhost:9000', timeout: 1s}
scenarios:
- name: delayed
  service: bank
  enabled: true
  seed: -9223372036854775808
  rules:
  - match: {method: GET, path: /balance}
    fault: {type: latency, duration: 5ms, probability: 0.3}
  - fault: {type: response_replacement, status: 201, body: synthetic}
`))
	if err != nil {
		t.Fatal(err)
	}
	revision := Revision{ID: 1, ChangedAt: time.Now().UTC(), Action: "initialised"}
	if err := store.Commit(t.Context(), 0, doc, revision); err != nil {
		t.Fatal(err)
	}
	second, err := Open(t.Context(), path)
	if err == nil {
		second.Close()
		t.Fatal("a second process could open the live database")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("SQLite did not write the catalog at the requested filename")
	}
	store = openTestStore(t, path)
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	got, rev, err := store.Load(t.Context())
	if err != nil || rev != revision || !reflect.DeepEqual(got, doc) {
		t.Fatalf("recovered %+v rev %+v, want %+v rev %+v, err %v", got, rev, doc, revision, err)
	}
}

func TestRollbackAndBoundedRevisionHistory(t *testing.T) {
	store := openTestStore(t, filepath.Join(privateDir(t), "state.db"))
	defer store.Close()
	rev := Revision{ID: 1, ChangedAt: time.Now().UTC(), Action: "initialised"}
	doc := config.Document{Services: []config.ServiceDefinition{{Name: "bank", Route: "/bank", Upstream: "http://localhost"}}}
	if err := store.Commit(t.Context(), 0, doc, rev); err != nil {
		t.Fatal(err)
	}

	// Fail after clearing the previous catalog and inserting new service rows.
	invalid := config.Document{Services: []config.ServiceDefinition{{Name: "other", Route: "/other", Upstream: "http://localhost"}},
		Scenarios: []config.ScenarioDefinition{{Name: "dangling", Service: "bank"}}}
	next := Revision{ID: 2, ChangedAt: rev.ChangedAt, Action: "imported"}
	if err := store.Commit(t.Context(), 1, invalid, next); err == nil {
		t.Fatal("invalid foreign key unexpectedly accepted")
	}
	if err := store.Commit(t.Context(), 0, doc, rev); !errors.Is(err, ErrRevision) {
		t.Fatalf("stale revision: %v", err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := store.Commit(cancelled, 1, doc, next); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled transaction: %v", err)
	}
	got, actual, err := store.Load(t.Context())
	if err != nil || actual != rev || len(got.Services) != 1 || got.Services[0] != doc.Services[0] {
		t.Fatalf("rollback left %+v at %+v, err %v", got, actual, err)
	}

	for i := uint64(2); i <= RevisionRetention+5; i++ {
		next.ID = i
		if err := store.Commit(t.Context(), i-1, doc, next); err != nil {
			t.Fatal(err)
		}
	}
	items, err := store.History(t.Context(), 0, RevisionRetention+1)
	if err != nil || len(items) != RevisionRetention || items[0].ID != RevisionRetention+5 || items[len(items)-1].ID != 6 {
		t.Fatalf("retention: items=%d err=%v", len(items), err)
	}
	page, err := store.History(t.Context(), 10, 2)
	if err != nil || len(page) != 2 || page[0].ID != 9 || page[1].ID != 8 {
		t.Fatalf("history page: %+v, %v", page, err)
	}
}

func TestRejectForeignDatabaseAndFutureSchema(t *testing.T) {
	path := filepath.Join(privateDir(t), "other.db")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE unrelated (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(t.Context(), path); err == nil {
		other.Close()
		t.Fatal("foreign database unexpectedly accepted")
	}
	path = filepath.Join(privateDir(t), "future.db")
	store := openTestStore(t, path)
	if _, err := store.db.Exec("PRAGMA user_version=3"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if future, err := Open(t.Context(), path); err == nil {
		future.Close()
		t.Fatal("future migration version unexpectedly accepted")
	}
}

func TestResolveCommitOutcome(t *testing.T) {
	store := openTestStore(t, filepath.Join(privateDir(t), "outcome.db"))
	defer store.Close()
	revision := Revision{ID: 1, ChangedAt: time.Now().UTC(), Action: "initialised"}
	if err := store.Commit(t.Context(), 0, config.Document{}, revision); err != nil {
		t.Fatal(err)
	}
	writeErr := errors.New("synthetic commit failure")
	if err := store.confirmCommit(0, 1, writeErr); err != nil {
		t.Fatalf("committed revision could not be verified: %v", err)
	}
	if err := store.confirmCommit(1, 2, writeErr); !errors.Is(err, writeErr) || errors.Is(err, ErrUnknownCommit) {
		t.Fatalf("rolled-back revision was not identified: %v", err)
	}
	if err := store.confirmCommit(2, 3, writeErr); !errors.Is(err, ErrUnknownCommit) {
		t.Fatalf("unexpected revision should trigger fail-closed recovery: %v", err)
	}

	// Simulate a driver returning a connection with an unfinished write.
	if _, err := store.db.Exec("BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	defer store.db.Exec("ROLLBACK")
	if err := store.confirmCommit(0, 1, writeErr); !errors.Is(err, ErrUnknownCommit) {
		t.Fatalf("revision read from an unfinished transaction: %v", err)
	}
}

func TestRejectUnsafeSQLiteSidecar(t *testing.T) {
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		t.Run(suffix, func(t *testing.T) {
			dir := privateDir(t)
			path := filepath.Join(dir, "catalog.db")
			if err := os.Mkdir(path+suffix, 0o700); err != nil {
				t.Fatal(err)
			}
			store, err := Open(t.Context(), path)
			if err == nil {
				store.Close()
				t.Fatal("non-regular sidecar accepted")
			}
			if !strings.Contains(err.Error(), "SQLite sidecar") {
				t.Fatal(err)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unsafe sidecar modified database startup state: %v", err)
			}
		})
	}
}

func TestOpenRejectsCorruptDatabaseWithoutReplacingBytes(t *testing.T) {
	path := filepath.Join(privateDir(t), "catalog.db")
	body := []byte("synthetic broken database")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if store, err := Open(t.Context(), path); err == nil {
		store.Close()
		t.Fatal("corrupt database accepted")
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != string(body) {
		t.Fatalf("database bytes changed after failed startup: %v", err)
	}
}

func TestCatalogSurvivesSQLitePageLimit(t *testing.T) {
	store := openTestStore(t, filepath.Join(privateDir(t), "capacity.db"))
	defer store.Close()
	original := config.Document{Services: []config.ServiceDefinition{{Name: "bank", Route: "/bank", Upstream: "http://localhost"}}}
	before := Revision{ID: 1, ChangedAt: time.Now().UTC(), Action: "initialised"}
	if err := store.Commit(t.Context(), 0, original, before); err != nil {
		t.Fatal(err)
	}
	var pages int
	if err := store.db.QueryRowContext(t.Context(), "PRAGMA page_count").Scan(&pages); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(t.Context(), fmt.Sprintf("PRAGMA max_page_count = %d", pages)); err != nil {
		t.Fatal(err)
	}
	large, err := config.ParseDocument(strings.NewReader("services: [{name: bank, route: /bank, upstream: 'http://localhost'}]\n" +
		"scenarios:\n  - name: synthetic\n    service: bank\n    rules:\n" +
		strings.Repeat("      - fault: {type: response_replacement, status: 201, body: "+strings.Repeat("x", 32000)+"}\n", 4)))
	if err != nil {
		t.Fatal(err)
	}
	failed := Revision{ID: 2, ChangedAt: before.ChangedAt, Action: "imported"}
	if err := store.Commit(t.Context(), 1, large, failed); err == nil || !strings.Contains(err.Error(), "database or disk is full") {
		t.Fatalf("expected SQLite page limit failure, got %v", err)
	}
	document, revision, err := store.Load(t.Context())
	if err != nil || revision.ID != before.ID || revision.Action != before.Action || !revision.ChangedAt.Equal(before.ChangedAt) ||
		len(document.Services) != 1 || document.Services[0] != original.Services[0] || len(document.Scenarios) != 0 {
		t.Fatalf("database did not retain the last committed catalog: revision=%d error=%v", revision.ID, err)
	}
}
