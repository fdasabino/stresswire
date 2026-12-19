package storage

import (
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/resilience"
)

func versionOneDatabase(t *testing.T) string {
	t.Helper()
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
	return path
}

func TestMigrationTwoRollbackAndRetry(t *testing.T) {
	path := versionOneDatabase(t)
	// Interrupt after migration DDL but before its marker and user_version
	// can commit. Open must release the exclusive lock on failure.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Let Open acquire the exclusive database lock between fixture statements.
	db.SetMaxIdleConns(0)
	_, err = db.Exec(`CREATE TRIGGER stop_upgrade BEFORE INSERT ON schema_migrations
		WHEN NEW.version = 2 BEGIN SELECT RAISE(ABORT, 'stop upgrade'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if store, err := Open(t.Context(), path); err == nil {
		store.Close()
		t.Fatal("migration committed despite the rejected marker")
	} else if !strings.Contains(err.Error(), "stop upgrade") {
		t.Fatalf("migration failed before reaching the marker: %v", err)
	}

	var version, markers, objects int
	err = db.QueryRow(`SELECT user_version, (SELECT count(*) FROM schema_migrations),
		(SELECT count(*) FROM sqlite_schema WHERE name GLOB 'resilience_*')
		FROM pragma_user_version`).Scan(&version, &markers, &objects)
	if err != nil || version != 1 || markers != 1 || objects != 0 {
		t.Fatalf("partial migration: version=%d markers=%d objects=%d err=%v", version, markers, objects, err)
	}
	if _, err := db.Exec("DROP TRIGGER stop_upgrade"); err != nil {
		t.Fatal(err)
	}
	store := openTestStore(t, path)
	defer store.Close()
	doc, revision, err := store.Load(t.Context())
	if err != nil || revision.ID != 1 || len(doc.Services) != 1 || doc.Services[0].Route != "/retained" {
		t.Fatalf("retry lost the original catalog: revision=%d err=%v", revision.ID, err)
	}
	if _, err := store.WriteSuite(t.Context(), resilience.Suite{Version: 1, ID: "retry"}, 0); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeVersionOneAndRecoverAbandonedRun(t *testing.T) {
	path := versionOneDatabase(t)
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
	historical := newStoredRun(first)
	if err := store.EnqueueRun(t.Context(), &historical); err != nil {
		t.Fatal(err)
	}
	historical.State, historical.Cleanup, historical.CompletedAt = resilience.Passed, "released", time.Now().UTC()
	historical.Tests = []resilience.TestResult{{Definition: resilience.Test{ID: "original"}, State: resilience.Passed}}
	if err := store.SaveRun(t.Context(), historical); err != nil {
		t.Fatal(err)
	}
	var before string
	if err := store.db.QueryRow("SELECT report FROM resilience_runs WHERE id=?", historical.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	run := newStoredRun(first)
	if err := store.EnqueueRun(t.Context(), &run); err != nil {
		t.Fatal(err)
	}
	run.State = resilience.Running
	run.StartedAt = time.Now().UTC()
	run.Tests = []resilience.TestResult{{Intent: resilience.IntentVerified, State: resilience.Running}}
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
		recovered.DefinitionRevision != first.Revision || recovered.Reason != "process_interrupted" || recovered.Duration != 0 ||
		len(recovered.Tests) != 1 || recovered.Tests[0].Intent != resilience.IntentVerified || recovered.Tests[0].State != resilience.ExecutionError {
		t.Fatalf("did not recover the durable run: %+v %v", recovered, err)
	}
	original, err := store.Run(t.Context(), historical.ID)
	if err != nil || original.State != resilience.Passed || len(original.Tests) != 1 ||
		original.Tests[0].State != resilience.Passed || original.Tests[0].Intent != "" {
		t.Fatalf("historical record changed: %+v %v", original, err)
	}
	var after string
	if err := store.db.QueryRow("SELECT report FROM resilience_runs WHERE id=?", historical.ID).Scan(&after); err != nil || after != before {
		t.Fatalf("restart rewrote the historical report: %v", err)
	}
	history, err := store.RunHistory(t.Context(), run.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].ID != historical.ID || history[0].History == nil {
		t.Fatalf("incorrect historical page: %+v", history)
	}
	summary := history[0].History
	if summary.CaseID != "original" || summary.CaseCount != 1 || !summary.StartedAt.IsZero() ||
		!slices.Equal(summary.Intents, []resilience.CaseIntent{resilience.IntentLegacy}) || len(summary.Assertions) != 0 {
		t.Fatalf("incorrect historical summary: %+v", summary)
	}
	if err := store.RecoverRuns(t.Context()); err != nil {
		t.Fatal(err)
	}
	recreated, err := store.WriteSuite(t.Context(), suite, 0)
	if err != nil || recreated.Revision <= first.Revision {
		t.Fatalf("recreated suite reused revision: %+v %v", recreated, err)
	}
	next := newStoredRun(recreated)
	if err := store.EnqueueRun(t.Context(), &next); err != nil {
		t.Fatalf("restart blocked the next run: %v", err)
	}
}

func TestSuiteOptimisticConcurrencyAndHistoryRetention(t *testing.T) {
	path := filepath.Join(privateDir(t), "retention.db")
	store := openTestStore(t, path)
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
	saved := make(map[uint64]string)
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
		var raw string
		if err := store.db.QueryRow("SELECT report FROM resilience_runs WHERE id=?", run.ID).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		saved[run.ID] = raw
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
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openTestStore(t, path)
	defer reopened.Close()
	current, err := reopened.Suite(t.Context(), definition.ID)
	if err != nil || current.Revision != record.Revision {
		t.Fatalf("current suite after pruning: revision=%d err=%v", current.Revision, err)
	}
	for i, summary := range list {
		id := uint64(len(saved) - i)
		if id != summary.ID {
			t.Fatalf("retained id=%d want %d", summary.ID, id)
		}
		run, err := reopened.Run(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		run.State = resilience.Failed
		if err := reopened.SaveRun(t.Context(), run); !errors.Is(err, resilience.ErrConflict) {
			t.Fatalf("terminal update id=%d: %v", id, err)
		}
		var raw string
		if err := reopened.db.QueryRow("SELECT report FROM resilience_runs WHERE id=?", id).Scan(&raw); err != nil || raw != saved[id] {
			t.Fatalf("retained report changed id=%d err=%v", id, err)
		}
	}
}

func newStoredRun(record resilience.SuiteRecord) resilience.Run {
	return resilience.Run{
		Suite: record.Suite.ID, CatalogRevision: 1, DefinitionRevision: record.Revision,
		State: resilience.Queued, QueuedAt: time.Now().UTC(), Cleanup: "pending",
	}
}

func TestRunReportSizeBoundary(t *testing.T) {
	store := openTestStore(t, filepath.Join(privateDir(t), "report-budget.db"))
	defer store.Close()
	suite, err := store.WriteSuite(t.Context(), resilience.Suite{Version: 1, ID: "report-budget"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertions := []resilience.AssertionResult{
		{Type: "requests_min", State: resilience.Passed, ObservedCount: new(8)},
		{Type: "status_equals", State: resilience.Failed, ObservedStatus: 503},
	}
	samples := []resilience.ProxyEvidence{
		{RequestID: 1, Service: "example"},
		{RequestID: 2, Service: "example"},
		{RequestID: 3, Service: "example", UpstreamError: true},
		{RequestID: 4, Service: "example", Fault: "latency"},
		{RequestID: 5, Service: "example", UpstreamResponded: true},
	}
	for _, test := range []struct {
		name        string
		delta       int
		wantIDs     []uint64
		irreducible bool
	}{
		{name: "below", delta: -1, wantIDs: []uint64{1, 2, 3, 4, 5}},
		{name: "exact", wantIDs: []uint64{1, 2, 3, 4, 5}},
		{name: "one-byte-over", delta: 1, wantIDs: []uint64{1, 3, 4, 5}},
		{name: "irreducible", delta: 1024, irreducible: true},
		{name: "subsequent", wantIDs: []uint64{1, 2, 3, 4, 5}},
	} {
		t.Run(test.name, func(t *testing.T) {
			run := newStoredRun(suite)
			if err := store.EnqueueRun(t.Context(), &run); err != nil {
				t.Fatal(err)
			}
			run.State, run.Cleanup, run.CompletedAt = resilience.Failed, "released", time.Now().UTC()
			run.Reason = "x"
			run.Tests = []resilience.TestResult{{
				ScenarioService: "example", State: resilience.Failed,
				Steps: []resilience.StepResult{{
					Kind: "request", State: resilience.Failed, Assertions: assertions,
					Evidence: &resilience.Evidence{Correlated: 8, Observations: samples},
				}},
			}}
			raw, err := json.Marshal(run, config.JSONOptions())
			if err != nil {
				t.Fatal(err)
			}
			run.Reason = strings.Repeat("x", resilience.MaxReportBytes+test.delta-len(raw)+1)
			err = store.SaveRun(t.Context(), run)
			if test.irreducible {
				if !errors.Is(err, resilience.ErrReportTooLarge) {
					t.Fatalf("oversized report: %v", err)
				}
				prior, err := store.Run(t.Context(), run.ID)
				if err != nil || prior.State != resilience.Queued {
					t.Fatalf("oversized write changed the previous record: state=%s err=%v", prior.State, err)
				}
				if err := store.SaveRun(t.Context(), run.ReportSizeFailure()); err != nil {
					t.Fatal(err)
				}
				terminal, err := store.Run(t.Context(), run.ID)
				if err != nil || terminal.State != resilience.ExecutionError || terminal.Cleanup != "released" {
					t.Fatalf("bounded failure report: state=%s cleanup=%s err=%v", terminal.State, terminal.Cleanup, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var storedBytes int
			if err := store.db.QueryRow("SELECT length(report) FROM resilience_runs WHERE id=?", run.ID).Scan(&storedBytes); err != nil {
				t.Fatal(err)
			}
			if storedBytes > resilience.MaxReportBytes || test.delta <= 0 && storedBytes != resilience.MaxReportBytes+test.delta {
				t.Fatalf("unexpected stored report length: %d bytes", storedBytes)
			}
			persisted, err := store.Run(t.Context(), run.ID)
			if err != nil {
				t.Fatal(err)
			}
			step := persisted.Tests[0].Steps[0]
			var ids []uint64
			for _, sample := range step.Evidence.Observations {
				ids = append(ids, sample.RequestID)
			}
			if persisted.State != run.State || persisted.Cleanup != run.Cleanup || step.Evidence.Correlated != 8 ||
				!reflect.DeepEqual(step.Assertions, assertions) || !slices.Equal(ids, test.wantIDs) {
				t.Fatalf("persisted evidence changed: state=%s cleanup=%s count=%d samples=%v", persisted.State, persisted.Cleanup, step.Evidence.Correlated, ids)
			}
			trimmed := slices.Contains(step.Evidence.Limitations, resilience.ReportSamplesTruncated)
			if trimmed != (test.delta > 0) || len(run.Tests[0].Steps[0].Evidence.Observations) != len(samples) ||
				len(run.Tests[0].Steps[0].Evidence.Limitations) != 0 {
				t.Fatal("incorrect truncation marker or mutation of the original report")
			}
		})
	}
}
