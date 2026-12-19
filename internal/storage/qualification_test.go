package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
)

// The normal rollback test lowers the limit. This opt-in rehearsal fills the
// actual page budget in a disposable database without exhausting the host.
func TestQualificationPageBudget(t *testing.T) {
	if os.Getenv("STRESSWIRE_PAGE_BUDGET") != "1" {
		t.Skip("requires disposable storage for the 48 MiB page rehearsal")
	}
	path := filepath.Join(privateDir(t), "page-budget.db")
	s := openTestStore(t, path)
	defer s.Close()
	doc := config.Document{Services: []config.ServiceDefinition{{Name: "bank", Route: "/bank", Upstream: "http://127.0.0.1:8092"}}}
	if err := s.Commit(t.Context(), 0, doc, Revision{ID: 1, ChangedAt: time.Now().UTC(), Action: "initialised"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("CREATE TABLE fixture (payload BLOB)"); err != nil {
		t.Fatal(err)
	}
	pages := func() int {
		t.Helper()
		var n int
		if err := s.db.QueryRow("PRAGMA page_count").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const limit = maxDatabaseBytes / pageSizeBytes
	// Each overflow page reserves four bytes for the next page number.
	const insert = "INSERT INTO fixture VALUES (zeroblob(?))"
	if _, err := s.db.Exec(insert, (limit-pages()-1)*(pageSizeBytes-4)); err != nil {
		t.Fatal(err)
	}
	if n := pages(); n != limit-1 {
		t.Fatalf("below limit: %d pages", n)
	}
	if _, err := s.db.Exec(insert, 4500); err != nil {
		t.Fatal(err)
	}
	if n := pages(); n != limit {
		t.Fatalf("at limit: %d pages", n)
	}
	if _, err := s.db.Exec(insert, 4500); err == nil || !strings.Contains(err.Error(), "database or disk is full") {
		t.Fatalf("above limit: %v", err)
	}
	var rows int
	if err := s.db.QueryRow("SELECT count(*) FROM fixture").Scan(&rows); err != nil || rows != 2 || pages() != limit {
		t.Fatalf("partial insert: rows=%d err=%v", rows, err)
	}
	wal, err := os.Stat(path + "-wal")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("page counts %d, %d, refused %d, WAL before explicit checkpoint %d bytes", limit-1, limit, limit+1, wal.Size())
	if _, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	if wal, err := os.Stat(path + "-wal"); err != nil || wal.Size() != 0 {
		t.Fatalf("checkpoint: %v %v", wal, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openTestStore(t, path)
	defer reopened.Close()
	var check string
	if err := reopened.db.QueryRow("PRAGMA integrity_check").Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity: %s %v", check, err)
	}
	var violations int
	if err := reopened.db.QueryRow("SELECT count(*) FROM pragma_foreign_key_check").Scan(&violations); err != nil || violations != 0 {
		t.Fatalf("foreign keys: %d %v", violations, err)
	}
	got, rev, err := reopened.Load(t.Context())
	if err != nil || rev.ID != 1 || len(got.Services) != 1 || got.Services[0] != doc.Services[0] {
		t.Fatalf("reopened catalog: revision=%d err=%v", rev.ID, err)
	}
}
