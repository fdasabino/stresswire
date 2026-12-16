package management

import (
	"bytes"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/fdasabino/stresswire/internal/resilience"
	"github.com/fdasabino/stresswire/internal/storage"
	"go.yaml.in/yaml/v3"
)

// MountResilience installs managed test routes before the listener starts.
func (a *API) MountResilience(store *storage.Store, runner *resilience.Runner) {
	m := resilienceAPI{a, store, runner}
	a.mount("/test-targets", get(m.targets))
	a.mount("/test-suites", get(m.suites), post(m.createSuite))
	a.mount("/test-definitions/validate", post(m.validate))
	a.mount("/test-definitions/import", post(m.importSuite))
	a.mount("/test-suites/{id}", get(m.suite), endpoint{"PUT", m.replaceSuite}, endpoint{"DELETE", m.deleteSuite})
	a.mount("/test-suites/{id}/export", get(m.exportSuite))
	a.mount("/test-suites/{id}/tests", get(m.tests), post(m.editTest("create")))
	a.mount("/test-suites/{id}/tests/{test}", get(m.test), endpoint{"PUT", m.editTest("replace")}, endpoint{"DELETE", m.editTest("delete")})
	a.mount("/test-suites/{id}/run", post(m.start))
	a.mount("/test-suites/{id}/tests/{test}/run", post(m.start))
	a.mount("/test-runs", get(m.history))
	a.mount("/test-runs/{run}", get(m.run))
	a.mount("/test-runs/{run}/cancel", post(m.cancel))
	a.mount("/test-runs/{run}/report", get(m.report))
	a.mount("/test-runs/{run}/report/junit", get(m.junit))
	a.mount("/test-runs/{run}/traffic/{request}", get(m.traffic))
}

type resilienceAPI struct {
	*API
	store  *storage.Store
	runner *resilience.Runner
}

func (m resilienceAPI) targets(w http.ResponseWriter, _ *http.Request) {
	data(w, http.StatusOK, m.runner.Targets())
}

func (m resilienceAPI) handle(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, resilience.ErrRevision):
		current, err := m.store.Suite(r.Context(), r.PathValue("id"))
		if err == nil {
			w.Header().Set("ETag", suiteTag(current.Revision))
		}
		fail(w, http.StatusPreconditionFailed, "stale_suite_revision", "test suite revision has changed")
	case errors.Is(err, resilience.ErrNotFound):
		fail(w, http.StatusNotFound, "not_found", "test suite, case or run not found")
	case errors.Is(err, resilience.ErrConflict):
		fail(w, http.StatusConflict, "conflict", "test resource conflicts with its existing state")
	case errors.Is(err, resilience.ErrCapacity):
		fail(w, http.StatusConflict, "test_capacity", "test capacity reached")
	case errors.Is(err, resilience.ErrDisabled):
		fail(w, http.StatusServiceUnavailable, "test_execution_unavailable", "test execution requires a configured target allowlist")
	case errors.Is(err, resilience.ErrInvalid):
		fail(w, http.StatusUnprocessableEntity, "invalid_test_definition", err.Error())
	default:
		if m.logger != nil {
			m.logger.Error("resilience storage operation failed", "code", "storage_failure")
		}
		fail(w, http.StatusServiceUnavailable, "storage_failure", "resilience storage is unavailable")
	}
}

func suiteTag(rev uint64) string { return `"suite-` + strconv.FormatUint(rev, 10) + `"` }

func suiteRevision(w http.ResponseWriter, r *http.Request, required bool) (uint64, bool) {
	tags := r.Header.Values("If-Match")
	if len(tags) == 0 {
		if !required {
			return 0, true
		}
		fail(w, http.StatusPreconditionRequired, "suite_revision_required", "send the current suite ETag in If-Match")
		return 0, false
	}
	if len(tags) == 1 {
		rev, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(tags[0], `"suite-`), `"`), 10, 64)
		if err == nil && rev > 0 && rev <= storage.MaxRevision && tags[0] == suiteTag(rev) {
			return rev, true
		}
	}
	fail(w, http.StatusBadRequest, "invalid_suite_revision", "If-Match must contain one strong test suite ETag")
	return 0, false
}

func suiteResponse(w http.ResponseWriter, status int, record resilience.SuiteRecord) {
	w.Header().Set("ETag", suiteTag(record.Revision))
	data(w, status, record)
}

func readDefinition[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var result T
	raw, ok := readBody(w, r, "application/json", resilience.MaxDefinitionBytes)
	if ok && !decodeObject(raw, &result) {
		fail(w, http.StatusBadRequest, "invalid_json", "expected one test definition with valid, unique and documented fields")
		ok = false
	}
	return result, ok
}

func (m resilienceAPI) readYAML(w http.ResponseWriter, r *http.Request) (resilience.Suite, bool) {
	raw, ok := readBody(w, r, "application/yaml", resilience.MaxDefinitionBytes)
	if !ok {
		return resilience.Suite{}, false
	}
	suite, err := resilience.ParseSuite(bytes.NewReader(raw))
	if err != nil {
		m.handle(w, r, err)
		return resilience.Suite{}, false
	}
	return suite, true
}

func (m resilienceAPI) suites(w http.ResponseWriter, r *http.Request) {
	records, err := m.store.Suites(r.Context())
	if err != nil {
		m.handle(w, r, err)
		return
	}
	data(w, http.StatusOK, records)
}

func (m resilienceAPI) readSuite(w http.ResponseWriter, r *http.Request) (resilience.SuiteRecord, bool) {
	id := r.PathValue("id")
	if !resilience.ValidID(id) {
		m.handle(w, r, resilience.ErrNotFound)
		return resilience.SuiteRecord{}, false
	}
	record, err := m.store.Suite(r.Context(), id)
	if err != nil {
		m.handle(w, r, err)
	}
	return record, err == nil
}

func (m resilienceAPI) suite(w http.ResponseWriter, r *http.Request) {
	if record, ok := m.readSuite(w, r); ok {
		suiteResponse(w, http.StatusOK, record)
	}
}

func (m resilienceAPI) saveSuite(w http.ResponseWriter, r *http.Request, suite resilience.Suite, revision uint64) {
	if err := m.runner.Validate(suite); err != nil {
		m.handle(w, r, err)
		return
	}
	record, err := m.store.WriteSuite(r.Context(), suite, revision)
	if err != nil {
		r.SetPathValue("id", suite.ID)
		m.handle(w, r, err)
		return
	}
	status := http.StatusOK
	if revision == 0 {
		status = http.StatusCreated
		w.Header().Set("Location", prefix+"/test-suites/"+record.Suite.ID)
	}
	suiteResponse(w, status, record)
}

func (m resilienceAPI) createSuite(w http.ResponseWriter, r *http.Request) {
	if suite, ok := readDefinition[resilience.Suite](w, r); ok {
		m.saveSuite(w, r, suite, 0)
	}
}

func (m resilienceAPI) replaceSuite(w http.ResponseWriter, r *http.Request) {
	rev, ok := suiteRevision(w, r, true)
	if !ok {
		return
	}
	suite, ok := readDefinition[resilience.Suite](w, r)
	if !ok {
		return
	}
	if suite.ID != r.PathValue("id") {
		fail(w, http.StatusUnprocessableEntity, "immutable_id", "suite id must match the request path")
		return
	}
	m.saveSuite(w, r, suite, rev)
}

func (m resilienceAPI) deleteSuite(w http.ResponseWriter, r *http.Request) {
	if rev, ok := suiteRevision(w, r, true); ok {
		if err := m.store.DeleteSuite(r.Context(), r.PathValue("id"), rev); err != nil {
			m.handle(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (m resilienceAPI) validate(w http.ResponseWriter, r *http.Request) {
	if suite, ok := m.readYAML(w, r); ok {
		if err := m.runner.Validate(suite); err != nil {
			m.handle(w, r, err)
			return
		}
		data(w, http.StatusOK, struct {
			Valid bool `json:"valid"`
		}{true})
	}
}

func (m resilienceAPI) importSuite(w http.ResponseWriter, r *http.Request) {
	rev, ok := suiteRevision(w, r, false)
	if ok {
		if suite, ok := m.readYAML(w, r); ok {
			m.saveSuite(w, r, suite, rev)
		}
	}
}

func (m resilienceAPI) exportSuite(w http.ResponseWriter, r *http.Request) {
	record, ok := m.readSuite(w, r)
	if !ok {
		return
	}
	body, err := yaml.Marshal(record.Suite)
	if err != nil || len(body) > resilience.MaxDefinitionBytes {
		fail(w, http.StatusServiceUnavailable, "export_failure", "could not export this test definition")
		return
	}
	w.Header().Set("ETag", suiteTag(record.Revision))
	w.Header().Set("Content-Type", "application/yaml")
	w.Header().Set("Content-Disposition", `attachment; filename="stresswire-test-suite.yaml"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (m resilienceAPI) tests(w http.ResponseWriter, r *http.Request) {
	if record, ok := m.readSuite(w, r); ok {
		w.Header().Set("ETag", suiteTag(record.Revision))
		data(w, http.StatusOK, record.Suite.Tests)
	}
}

func (m resilienceAPI) test(w http.ResponseWriter, r *http.Request) {
	record, ok := m.readSuite(w, r)
	if !ok {
		return
	}
	index := findTest(record.Suite, r.PathValue("test"))
	if index < 0 {
		m.handle(w, r, resilience.ErrNotFound)
		return
	}
	w.Header().Set("ETag", suiteTag(record.Revision))
	data(w, http.StatusOK, record.Suite.Tests[index])
}

func findTest(suite resilience.Suite, id string) int {
	return slices.IndexFunc(suite.Tests, func(test resilience.Test) bool { return test.ID == id })
}

func (m resilienceAPI) editTest(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rev, ok := suiteRevision(w, r, true)
		if !ok {
			return
		}
		record, ok := m.readSuite(w, r)
		if !ok {
			return
		}
		if record.Revision != rev {
			m.handle(w, r, resilience.ErrRevision)
			return
		}
		id := r.PathValue("test")
		if action == "delete" {
			index := findTest(record.Suite, id)
			if index < 0 {
				m.handle(w, r, resilience.ErrNotFound)
				return
			}
			record.Suite.Tests = slices.Delete(record.Suite.Tests, index, index+1)
		} else {
			value, ok := readDefinition[resilience.Test](w, r)
			if !ok {
				return
			}
			if action == "create" {
				if findTest(record.Suite, value.ID) >= 0 {
					m.handle(w, r, resilience.ErrConflict)
					return
				}
				record.Suite.Tests = append(record.Suite.Tests, value)
			} else {
				index := findTest(record.Suite, id)
				if index < 0 {
					m.handle(w, r, resilience.ErrNotFound)
					return
				}
				if value.ID != id {
					fail(w, http.StatusUnprocessableEntity, "immutable_id", "test id must match the request path")
					return
				}
				record.Suite.Tests[index] = value
			}
		}
		m.saveSuite(w, r, record.Suite, rev)
	}
}

func (m resilienceAPI) start(w http.ResponseWriter, r *http.Request) {
	rev, ok := suiteRevision(w, r, true)
	if !ok {
		return
	}
	record, ok := m.readSuite(w, r)
	if !ok {
		return
	}
	if record.Revision != rev {
		m.handle(w, r, resilience.ErrRevision)
		return
	}
	id, err := m.runner.Start(r.Context(), record, r.PathValue("test"))
	if err != nil {
		m.handle(w, r, err)
		return
	}
	w.Header().Set("Location", prefix+"/test-runs/"+strconv.FormatUint(id, 10))
	data(w, http.StatusAccepted, runReference{ID: id})
}

type runReference struct {
	ID uint64 `json:"id"`
}

func (m resilienceAPI) history(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	view := query["view"]
	if len(view) != 0 && (len(view) != 1 || view[0] != "summary") {
		fail(w, http.StatusBadRequest, "invalid_query", "invalid run history view")
		return
	}
	query.Del("view")
	before, limit, ok := paginateQuery(w, query, err, "before", storage.MaxRevision)
	if !ok {
		return
	}
	list := m.store.Runs
	if len(view) != 0 {
		list = m.store.RunHistory
	}
	items, err := list(r.Context(), before, limit+1)
	if err != nil {
		m.handle(w, r, err)
		return
	}
	var next uint64
	if len(items) > limit {
		items = items[:limit]
		next = items[limit-1].ID
	}
	data(w, http.StatusOK, struct {
		Items []resilience.RunSummary `json:"items"`
		Next  uint64                  `json:"next_before,omitzero"`
	}{items, next})
}

func (m resilienceAPI) readRun(w http.ResponseWriter, r *http.Request) (resilience.Run, bool) {
	raw := r.PathValue("run")
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 || id > storage.MaxRevision || strconv.FormatUint(id, 10) != raw {
		m.handle(w, r, resilience.ErrNotFound)
		return resilience.Run{}, false
	}
	run, err := m.store.Run(r.Context(), id)
	if err != nil {
		m.handle(w, r, err)
	}
	return run, err == nil
}

func (m resilienceAPI) run(w http.ResponseWriter, r *http.Request) {
	if run, ok := m.readRun(w, r); ok {
		if m.runner.NeedsRecovery(run.ID) {
			run.Cleanup = "recovery_required"
			run.Reason = "terminal_state_write_failed_restart_required"
		}
		data(w, http.StatusOK, run)
	}
}

func (m resilienceAPI) cancel(w http.ResponseWriter, r *http.Request) {
	if run, ok := m.readRun(w, r); ok {
		if run.State != resilience.Queued && run.State != resilience.Running {
			fail(w, http.StatusConflict, "run_finished", "the run already has a terminal outcome")
		} else if m.runner.Cancel(run.ID) {
			data(w, http.StatusAccepted, runReference{ID: run.ID})
		} else {
			fail(w, http.StatusConflict, "run_unavailable", "the persisted run is no longer executing; refresh its state")
		}
	}
}

func (m resilienceAPI) finishedRun(w http.ResponseWriter, r *http.Request) (resilience.Run, bool) {
	run, ok := m.readRun(w, r)
	if !ok {
		return run, false
	}
	if run.State == resilience.Queued || run.State == resilience.Running {
		fail(w, http.StatusConflict, "run_in_progress", "a report is available after the run finishes")
		return run, false
	}
	return run, true
}

func (m resilienceAPI) report(w http.ResponseWriter, r *http.Request) {
	run, ok := m.finishedRun(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="stresswire-test-report.json"`)
	writeJSON(w, http.StatusOK, run)
}

func (m resilienceAPI) junit(w http.ResponseWriter, r *http.Request) {
	run, ok := m.finishedRun(w, r)
	if !ok {
		return
	}
	body, err := resilience.JUnit(run)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "export_failure", "could not export this test report")
		return
	}
	w.Header().Set("Content-Type", "application/xml")
	w.Header().Set("Content-Disposition", `attachment; filename="stresswire-test-report.xml"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (m resilienceAPI) traffic(w http.ResponseWriter, r *http.Request) {
	run, ok := m.readRun(w, r)
	if !ok {
		return
	}
	raw := r.PathValue("request")
	id, err := strconv.ParseUint(raw, 10, 64)
	if err == nil && id != 0 && id <= storage.MaxRevision && strconv.FormatUint(id, 10) == raw &&
		m.recent != nil && m.runner.OwnsTraffic(run.ID) && run.HasObservation(id) {
		if entry, found := m.recent.Request(id); found {
			data(w, http.StatusOK, entry)
			return
		}
	}
	fail(w, http.StatusNotFound, "traffic_unavailable", "the associated traffic event is unavailable")
}
