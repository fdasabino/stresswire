package storage

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/resilience"
)

const runColumns = "id, suite, definition_revision, state, queued_at, completed_at, duration_ns, cleanup"

func scanSuite(row interface{ Scan(...any) error }) (result resilience.SuiteRecord, err error) {
	var raw []byte
	if err := row.Scan(&result.Revision, &raw); err != nil {
		return result, err
	}
	err = json.Unmarshal(raw, &result.Suite, config.JSONOptions())
	return result, err
}

func (s *Store) Suites(ctx context.Context) ([]resilience.SuiteRecord, error) {
	return readRows(ctx, s.db, "SELECT revision, definition FROM resilience_suites ORDER BY id", func(rows *sql.Rows) (resilience.SuiteRecord, error) {
		return scanSuite(rows)
	})
}

func (s *Store) Suite(ctx context.Context, id string) (resilience.SuiteRecord, error) {
	record, err := scanSuite(s.db.QueryRowContext(ctx, "SELECT revision, definition FROM resilience_suites WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		err = resilience.ErrNotFound
	}
	return record, err
}

func (s *Store) WriteSuite(ctx context.Context, suite resilience.Suite, expected uint64) (resilience.SuiteRecord, error) {
	var result resilience.SuiteRecord
	if err := suite.Validate(); err != nil {
		return result, err
	}
	raw, err := json.Marshal(suite, config.JSONOptions())
	if err != nil {
		return result, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	var current uint64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce((SELECT revision FROM resilience_suites WHERE id = ?),0)", suite.ID).Scan(&current); err != nil {
		return result, err
	}
	switch {
	case expected == 0 && current != 0:
		return result, resilience.ErrConflict
	case expected != 0 && current == 0:
		return result, resilience.ErrNotFound
	case expected != current:
		return result, resilience.ErrRevision
	}
	if current == 0 {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM resilience_suites").Scan(&count); err != nil {
			return result, err
		}
		if count >= resilience.MaxSuites {
			return result, resilience.ErrCapacity
		}
	}
	if err := tx.QueryRowContext(ctx,
		"INSERT INTO resilience_revisions (suite,created_at,definition) VALUES (?,?,?) RETURNING revision",
		suite.ID, time.Now().UTC().Format(time.RFC3339Nano), raw).Scan(&result.Revision); err != nil {
		return result, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO resilience_suites (id,revision,definition) VALUES (?,?,?)
		ON CONFLICT (id) DO UPDATE SET revision=excluded.revision,definition=excluded.definition`, suite.ID, result.Revision, raw)
	if err != nil {
		return result, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM resilience_revisions WHERE revision <= ?", int64(result.Revision)-resilience.RevisionRetention); err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return resilience.SuiteRecord{}, fmt.Errorf("commit suite definition: %w", err)
	}
	result.Suite = suite
	return result, nil
}

func (s *Store) DeleteSuite(ctx context.Context, id string, expected uint64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current uint64
	err = tx.QueryRowContext(ctx, "SELECT revision FROM resilience_suites WHERE id = ?", id).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return resilience.ErrNotFound
	}
	if err != nil {
		return err
	}
	if expected != current {
		return resilience.ErrRevision
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM resilience_suites WHERE id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) EnqueueRun(ctx context.Context, run *resilience.Run) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Pin the definition revision at admission. A concurrent PUT cannot
	// replace a plan between the API read and this transaction.
	var current uint64
	err = tx.QueryRowContext(ctx, "SELECT revision FROM resilience_suites WHERE id = ?", run.Suite).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return resilience.ErrNotFound
	}
	if err != nil {
		return err
	}
	if current != run.DefinitionRevision {
		return resilience.ErrRevision
	}
	raw, err := marshalRunReport(*run)
	if err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO resilience_runs (suite,definition_revision,state,queued_at,cleanup,report)
		VALUES (?,?,'queued',?,'pending',?) RETURNING id`, run.Suite, run.DefinitionRevision, run.QueuedAt.Format(time.RFC3339Nano), raw).Scan(&run.ID); err != nil {
		return err
	}
	raw, err = marshalRunReport(*run)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE resilience_runs SET report=? WHERE id=?", raw, run.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM resilience_runs WHERE id <= ? AND state NOT IN ('queued','running')", int64(run.ID)-resilience.RunRetention); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SaveRun(ctx context.Context, run resilience.Run) error {
	return saveRun(ctx, s.db, run)
}

func saveRun(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, run resilience.Run) error {
	raw, err := marshalRunReport(run)
	if err != nil {
		return err
	}
	var completed any
	if !run.CompletedAt.IsZero() {
		completed = run.CompletedAt.Format(time.RFC3339Nano)
	}
	result, err := db.ExecContext(ctx, `UPDATE resilience_runs SET state=?,completed_at=?,duration_ns=?,cleanup=?,report=?
		WHERE id=? AND state IN ('queued','running')`, run.State, completed, int64(run.Duration), run.Cleanup, raw, run.ID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		err = resilience.ErrConflict
	}
	return err
}

func marshalRunReport(run resilience.Run) ([]byte, error) {
	raw, err := json.Marshal(run, config.JSONOptions())
	if err != nil || len(raw) <= resilience.MaxReportBytes {
		return raw, err
	}

	// Copy the report view so persistence never alters the runner's evidence.
	run.Tests = slices.Clone(run.Tests)
	for i := range run.Tests {
		test := &run.Tests[i]
		test.Steps = slices.Clone(test.Steps)
		for j := range test.Steps {
			step := &test.Steps[j]
			if step.Evidence != nil && len(step.Evidence.Observations) > 4 {
				step.Evidence = compactReportEvidence(*step.Evidence, test.ScenarioService, len(run.DiagnosticGuidance) != 0)
			}
		}
	}
	raw, err = json.Marshal(run, config.JSONOptions())
	if err != nil {
		return nil, err
	}
	if len(raw) > resilience.MaxReportBytes {
		return nil, resilience.ErrReportTooLarge
	}
	return raw, nil
}

func compactReportEvidence(evidence resilience.Evidence, service string, diagnostics bool) *resilience.Evidence {
	samples := evidence.Observations
	// Retain the first sample and representatives of the injected fault,
	// genuine failure, and restored upstream response when present.
	keep := []int{
		0,
		slices.IndexFunc(samples, func(sample resilience.ProxyEvidence) bool { return sample.Fault != "" }),
		slices.IndexFunc(samples, func(sample resilience.ProxyEvidence) bool { return sample.UpstreamError }),
		slices.IndexFunc(samples, func(sample resilience.ProxyEvidence) bool {
			return sample.Service == service && sample.UpstreamResponded && !sample.UpstreamError && sample.Fault == ""
		}),
	}
	evidence.Observations = make([]resilience.ProxyEvidence, 0, len(keep))
	for i, sample := range samples {
		if slices.Contains(keep, i) {
			evidence.Observations = append(evidence.Observations, sample)
		}
	}
	evidence.MarkSamplesTruncated(diagnostics)
	return &evidence
}

func (s *Store) Run(ctx context.Context, id uint64) (run resilience.Run, err error) {
	var raw []byte
	err = s.db.QueryRowContext(ctx, "SELECT report FROM resilience_runs WHERE id=?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return run, resilience.ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal(raw, &run, config.JSONOptions())
	}
	return run, err
}

func (s *Store) Runs(ctx context.Context, before uint64, limit int) ([]resilience.RunSummary, error) {
	return s.runs(ctx, before, limit, false)
}

func (s *Store) RunHistory(ctx context.Context, before uint64, limit int) ([]resilience.RunSummary, error) {
	return s.runs(ctx, before, limit, true)
}

func (s *Store) runs(ctx context.Context, before uint64, limit int, history bool) ([]resilience.RunSummary, error) {
	if before == 0 {
		before = MaxRevision + 1
	}
	columns := runColumns + ", NULL"
	if history {
		// Project from the existing report for both old and new records. Only
		// these scalars and counts cross the SQLite boundary for each page row.
		columns = runColumns + `, (
			SELECT json_object(
				'started_at', json_extract(CAST(report AS TEXT), '$.started_at'),
				'case_id', CASE count(*) WHEN 1 THEN max(json_extract(t.value, '$.definition.id')) END,
				'case_count', count(*),
				'intents', json_group_array(DISTINCT coalesce(nullif(json_extract(t.value, '$.intent'), ''), 'legacy')),
				'assertions', json((
					SELECT json_group_object(state, total)
					FROM (
						SELECT json_extract(a.value, '$.state') AS state, count(*) AS total
						FROM json_each(CAST(report AS TEXT), '$.tests') AS result,
						     json_each(result.value, '$.steps') AS step,
						     json_each(step.value, '$.assertions') AS a
						GROUP BY state
					)
				))
			)
			FROM json_each(CAST(report AS TEXT), '$.tests') AS t
		)`
	}
	return readRows(ctx, s.db, "SELECT "+columns+" FROM resilience_runs WHERE id < ? ORDER BY id DESC LIMIT ?", scanRunSummary, before, limit)
}

func scanRunSummary(row *sql.Rows) (result resilience.RunSummary, err error) {
	var queued string
	var completed, history sql.NullString
	err = row.Scan(&result.ID, &result.Suite, &result.DefinitionRevision, &result.State, &queued, &completed, &result.Duration, &result.Cleanup, &history)
	if err != nil {
		return result, err
	}
	result.QueuedAt, err = time.Parse(time.RFC3339Nano, queued)
	if err == nil && completed.Valid {
		result.CompletedAt, err = time.Parse(time.RFC3339Nano, completed.String)
	}
	if err == nil && history.Valid {
		err = json.Unmarshal([]byte(history.String), &result.History, config.JSONOptions())
	}
	return result, err
}

// RecoverRuns closes the single abandoned record before the new runner accepts work.
func (s *Store) RecoverRuns(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw []byte
	err = tx.QueryRowContext(ctx, "SELECT report FROM resilience_runs WHERE state IN ('queued','running')").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var run resilience.Run
	if err := json.Unmarshal(raw, &run, config.JSONOptions()); err != nil {
		return err
	}
	run.State, run.Cleanup, run.Reason = resilience.ExecutionError, "released_on_restart", "process_interrupted"
	run.CompletedAt = time.Now().UTC()
	// Do not report process downtime as execution time.
	for i := range run.Tests {
		test := &run.Tests[i]
		var last time.Duration
		for _, step := range test.Steps {
			last += step.Duration
		}
		run.Duration += last
		if test.State == resilience.Queued || test.State == resilience.Running {
			test.State, test.Duration, test.CompletedAt = resilience.ExecutionError, last, run.CompletedAt
		}
	}
	err = saveRun(ctx, tx, run)
	if errors.Is(err, resilience.ErrReportTooLarge) {
		err = saveRun(ctx, tx, run.ReportSizeFailure())
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
