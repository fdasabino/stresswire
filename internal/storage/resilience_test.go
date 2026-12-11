package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stresswire/stresswire/internal/resilience"
)

func TestUpgradeVersionOneAndRecoverAbandonedRun(t *testing.T) {
	path := filepath.Join(privateDir(t), "checkpoint-c.db")
	if err := prepareFile(path); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(schemaV1 + fmt.Sprintf(`
		INSERT INTO schema_migrations VALUES (1, '2026-01-01T00:00:00Z');
		INSERT INTO revisions VALUES (1, '2026-01-01T00:00:00Z', 'initialised', '');
		INSERT INTO services (name, ordinal, route, upstream) VALUES ('retained',0,'/retained','http://localhost:9000');
		PRAGMA application_id=%d; PRAGMA user_version=1;`, applicationID))
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	store := openTestStore(t, path)
	catalog, revision, err := store.Load(t.Context())
	if err != nil || revision.ID != 1 || len(catalog.Services) != 1 || catalog.Services[0].Name != "retained" {
		t.Fatalf("migration changed existing catalog: %+v %+v %v", catalog.Services, revision, err)
	}
	suite := resilience.Suite{Version: 1, ID: "retained-suite"}
	first, err := store.WriteSuite(t.Context(), suite, 0)
	if err != nil {
		t.Fatal(err)
	}
	run := newStoredRun(first)
	if err := store.EnqueueRun(t.Context(), &run); err != nil {
		t.Fatal(err)
	}
	run.State = resilience.Running
	run.StartedAt = time.Now().UTC()
	if err := store.SaveRun(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteSuite(t.Context(), suite.ID, first.Revision); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openTestStore(t, path)
	defer store.Close()
	if err := store.RecoverRuns(t.Context()); err != nil {
		t.Fatal(err)
	}
	recovered, err := store.Run(t.Context(), run.ID)
	if err != nil || recovered.State != resilience.ExecutionError || recovered.Cleanup != "released_on_restart" ||
		recovered.DefinitionRevision != first.Revision || recovered.Reason != "process_interrupted" || recovered.Duration != 0 {
		t.Fatalf("did not recover the durable run: %+v %v", recovered, err)
	}
	if err := store.RecoverRuns(t.Context()); err != nil {
		t.Fatal(err)
	}
	recreated, err := store.WriteSuite(t.Context(), suite, 0)
	if err != nil || recreated.Revision <= first.Revision {
		t.Fatalf("recreated suite reused revision: %+v %v", recreated, err)
	}
}

func TestSuiteOptimisticConcurrencyAndHistoryRetention(t *testing.T) {
	store := openTestStore(t, filepath.Join(privateDir(t), "retention.db"))
	defer store.Close()
	definition := resilience.Suite{Version: 1, ID: "sample"}
	record, err := store.WriteSuite(t.Context(), definition, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.WriteSuite(t.Context(), definition, 0); !errors.Is(err, resilience.ErrConflict) {
		t.Fatalf("duplicate suite: %v", err)
	}
	if err := store.DeleteSuite(t.Context(), definition.ID, record.Revision+1); !errors.Is(err, resilience.ErrRevision) {
		t.Fatalf("stale delete: %v", err)
	}
	if _, err := store.db.Exec(`CREATE TRIGGER stop_suite BEFORE UPDATE ON resilience_suites BEGIN SELECT raise(ABORT, 'fixture'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.WriteSuite(t.Context(), definition, record.Revision); err == nil {
		t.Fatal("expected suite transaction to roll back")
	}
	var count int
	if err := store.db.QueryRow("SELECT count(*) FROM resilience_revisions").Scan(&count); err != nil || count != 1 {
		t.Fatalf("orphaned revision: count=%d err=%v", count, err)
	}
	if _, err := store.db.Exec("DROP TRIGGER stop_suite"); err != nil {
		t.Fatal(err)
	}
	stale := record
	for range resilience.RunRetention + 2 {
		record, err = store.WriteSuite(t.Context(), definition, record.Revision)
		if err != nil {
			t.Fatal(err)
		}
		run := newStoredRun(record)
		if err := store.EnqueueRun(t.Context(), &run); err != nil {
			t.Fatal(err)
		}
		run.State, run.Cleanup, run.CompletedAt = resilience.Passed, "released", time.Now().UTC()
		if err := store.SaveRun(t.Context(), run); err != nil {
			t.Fatal(err)
		}
	}
	staleRun := newStoredRun(stale)
	if err := store.EnqueueRun(t.Context(), &staleRun); !errors.Is(err, resilience.ErrRevision) {
		t.Fatalf("runner queued a stale plan: %v", err)
	}
	list, err := store.Runs(t.Context(), 0, resilience.RunRetention*2)
	if err != nil || len(list) != resilience.RunRetention || list[len(list)-1].ID != 3 {
		t.Fatalf("bounded history count=%d err=%v", len(list), err)
	}
	if err := store.db.QueryRow("SELECT count(*) FROM resilience_revisions").Scan(&count); err != nil || count != resilience.RevisionRetention {
		t.Fatalf("bounded revisions count=%d err=%v", count, err)
	}
}

func newStoredRun(record resilience.SuiteRecord) resilience.Run {
	return resilience.Run{
		Suite: record.Suite.ID, CatalogRevision: 1, DefinitionRevision: record.Revision,
		State: resilience.Queued, QueuedAt: time.Now().UTC(), Cleanup: "pending",
	}
}
