package resilience

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

const maxRunTime = 2 * time.Minute
const writeTimeout = 2 * time.Second

type RunStore interface {
	EnqueueRun(context.Context, *Run) error
	SaveRun(context.Context, Run) error
}

type Capture func() (config.Document, uint64)

type Runner struct {
	store   RunStore
	proxy   *proxy.Handler
	capture Capture
	targets map[string]url.URL
	http    *http.Client
	recent  *telemetry.Recent
	logger  *slog.Logger

	ctx      context.Context
	stop     context.CancelFunc
	mu       sync.Mutex
	active   *execution
	recovery uint64
	traffic  [RunRetention]uint64
}

type execution struct {
	id     uint64
	cancel context.CancelFunc
	done   chan struct{}
}

type plan struct {
	run      Run
	baseline *proxy.Snapshot
	active   []*proxy.Snapshot
}

func NewRunner(ctx context.Context, store RunStore, handler *proxy.Handler, capture Capture, targets map[string]url.URL, recent *telemetry.Recent, logger *slog.Logger) *Runner {
	ctx, stop := context.WithCancel(ctx)
	transport := &http.Transport{
		DialContext:       (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		ForceAttemptHTTP2: true, DisableKeepAlives: true, DisableCompression: true,
		TLSHandshakeTimeout: 5 * time.Second, MaxResponseHeaderBytes: 32 << 10,
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return &Runner{
		store: store, proxy: handler, capture: capture, targets: maps.Clone(targets), http: client,
		recent: recent, logger: logger, ctx: ctx, stop: stop,
	}
}

func (r *Runner) Targets() []string { return slices.Sorted(maps.Keys(r.targets)) }

func (r *Runner) Validate(suite Suite) error {
	document, _ := r.capture()
	return ValidateSuite(suite, document, r.targets)
}

// ValidateSuite checks a portable suite against an explicit catalog and startup allowlist.
func ValidateSuite(suite Suite, document config.Document, targets map[string]url.URL) error {
	if err := suite.Validate(); err != nil {
		return err
	}
	return checkReferences(suite.Tests, document, targets)
}

func checkReferences(tests []Test, document config.Document, targets map[string]url.URL) error {
	services := make(map[string]bool, len(document.Services))
	dependencies := make(map[string]bool, len(document.Services))
	for _, service := range document.Services {
		services[service.Name] = true
		address, err := url.Parse(service.Upstream)
		if err != nil {
			return err
		}
		dependencies[authority(*address)] = true
	}
	for i, test := range tests {
		target, ok := targets[test.Target]
		if !ok {
			return invalid("tests[%d].target is absent from the startup allowlist", i)
		}
		listen, err := document.Startup.Compile()
		if err != nil {
			return err
		}
		if target.Host == listen.Server.Listen || dependencies[authority(target)] {
			return invalid("tests[%d].target must have an application authority distinct from the proxy and its dependencies", i)
		}
		var scenarioService string
		if test.Scenario != "" {
			index := slices.IndexFunc(document.Scenarios, func(s config.ScenarioDefinition) bool { return s.Name == test.Scenario })
			if index < 0 {
				return invalid("tests[%d].scenario does not exist in the catalog", i)
			}
			scenarioService = document.Scenarios[index].Service
		}
		for j, step := range test.Steps {
			for k, assertion := range step.Assertions {
				if assertion.Service != "" && !services[assertion.Service] {
					return invalid("tests[%d].steps[%d].assertions[%d].service does not exist in the catalog", i, j, k)
				}
				if test.Intent == IntentVerified && (assertion.Type == "fault_injected" || assertion.Type == "fault_within") &&
					assertion.Service != scenarioService {
					return invalid("tests[%d].steps[%d].assertions[%d].service must match the verified scenario's service", i, j, k)
				}
			}
		}
	}
	return nil
}

func authority(value url.URL) string {
	port := value.Port()
	if port == "" {
		port = "80"
		if value.Scheme == "https" {
			port = "443"
		}
	}
	return net.JoinHostPort(strings.ToLower(strings.TrimSuffix(value.Hostname(), ".")), port)
}

func (r *Runner) Start(ctx context.Context, record SuiteRecord, testID string) (uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.targets) == 0 || r.ctx.Err() != nil {
		return 0, ErrDisabled
	}
	if r.active != nil || r.recovery != 0 {
		return 0, ErrCapacity
	}
	work, err := r.prepare(record, testID)
	if err != nil {
		return 0, err
	}
	if err := r.store.EnqueueRun(ctx, &work.run); err != nil {
		return 0, err
	}
	if r.recent != nil {
		r.traffic[work.run.ID%RunRetention] = work.run.ID
	}
	life, cancel := context.WithTimeout(r.ctx, maxRunTime)
	job := &execution{id: work.run.ID, cancel: cancel, done: make(chan struct{})}
	r.active = job
	r.publish(work.run)
	go r.execute(life, job, work)
	return work.run.ID, nil
}

func (r *Runner) prepare(record SuiteRecord, testID string) (plan, error) {
	document, revision := r.capture()
	tests := record.Suite.Tests
	if testID != "" {
		index := slices.IndexFunc(tests, func(test Test) bool { return test.ID == testID })
		if index < 0 {
			return plan{}, ErrNotFound
		}
		tests = tests[index : index+1]
	}
	if len(tests) == 0 {
		return plan{}, invalid("suite has no tests to run")
	}
	if err := record.Suite.Validate(); err != nil {
		return plan{}, err
	}
	if err := checkReferences(tests, document, r.targets); err != nil {
		return plan{}, err
	}
	work := plan{run: Run{
		Suite: record.Suite.ID, DefinitionRevision: record.Revision, CatalogRevision: revision,
		State: Queued, QueuedAt: time.Now().UTC(), Cleanup: "pending",
		Tests:              make([]TestResult, len(tests)),
		DiagnosticGuidance: diagnosticGuidance(),
	}, active: make([]*proxy.Snapshot, len(tests))}
	document.Scenarios = slices.Clone(document.Scenarios)
	for i := range document.Scenarios {
		document.Scenarios[i].Enabled = false
	}
	baseline, err := document.Compile(true)
	if err != nil {
		return plan{}, err
	}
	work.baseline = r.proxy.Prepare(baseline, revision)
	for i, test := range tests {
		result := &work.run.Tests[i]
		*result = TestResult{
			Definition: test, Intent: test.caseIntent(), State: Queued,
			Steps: make([]StepResult, 0, len(test.Steps)),
		}
		if test.Scenario == "" {
			continue
		}
		index := slices.IndexFunc(document.Scenarios, func(s config.ScenarioDefinition) bool { return s.Name == test.Scenario })
		scenario := &document.Scenarios[index]
		raw, err := json.Marshal(scenario, config.JSONOptions())
		if err != nil {
			return plan{}, fmt.Errorf("fingerprint scenario: %w", err)
		}
		hash := sha256.Sum256(raw)
		scenario.Enabled = true
		active, err := document.Compile(true)
		scenario.Enabled = false
		if err != nil {
			return plan{}, err
		}
		work.active[i] = r.proxy.Prepare(active, revision)
		result.ScenarioService, result.ScenarioDigest = scenario.Service, hex.EncodeToString(hash[:])
	}
	return work, nil
}

func (r *Runner) NeedsRecovery(id uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.recovery != 0 && r.recovery == id
}

// OwnsTraffic excludes historical runs whose request IDs may have been reused.
func (r *Runner) OwnsTraffic(id uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return id != 0 && r.traffic[id%RunRetention] == id
}

func (r *Runner) Cancel(id uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active == nil || r.active.id != id {
		return false
	}
	r.active.cancel()
	return true
}

func (r *Runner) Shutdown(ctx context.Context) error {
	r.stop()
	r.mu.Lock()
	job := r.active
	r.mu.Unlock()
	if job == nil {
		return nil
	}
	select {
	case <-job.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runner) execute(ctx context.Context, job *execution, work plan) {
	var terminalWrite error
	defer func() {
		job.cancel()
		r.mu.Lock()
		r.active = nil
		if terminalWrite != nil {
			r.recovery = job.id
		}
		close(job.done)
		r.mu.Unlock()
	}()
	run := &work.run
	start := time.Now()
	run.StartedAt = start.UTC()
	run.State = Running
	err := r.save(*run)
	exitState, reason := Passed, ""
	if err == nil {
		r.publish(*run)
		for index := range run.Tests {
			if ctx.Err() != nil {
				exitState, reason = stopped(ctx.Err())
				break
			}
			cause, persistence := r.runTest(ctx, &work, index)
			if persistence != nil {
				exitState, reason = ExecutionError, cause
				break
			}
			current := run.Tests[index].State
			combined := mergeState(exitState, current)
			if combined != exitState || (combined == current && reason == "") {
				reason = cause
			}
			exitState = combined
			if ctx.Err() != nil {
				exitState, reason = stopped(ctx.Err())
				break
			}
		}
	} else if errors.Is(err, ErrReportTooLarge) {
		exitState, reason = ExecutionError, ReportSizeLimitReason
	} else {
		exitState, reason = ExecutionError, "running_state_write_failed"
	}
	for i := range run.Tests {
		if run.Tests[i].State == Queued || run.Tests[i].State == Running {
			run.Tests[i].State = exitState
		}
	}
	run.State, run.Reason = exitState, reason
	run.CompletedAt, run.Duration, run.Cleanup = time.Now().UTC(), time.Since(start), "released"
	terminalWrite = r.save(*run)
	if errors.Is(terminalWrite, ErrReportTooLarge) {
		*run = run.ReportSizeFailure()
		terminalWrite = r.save(*run)
	}
	if terminalWrite == nil {
		r.publish(*run)
	} else if r.logger != nil {
		r.logger.Error("could not persist terminal resilience run; restart required", "run_id", run.ID)
	}
}

func (r *Runner) runTest(parent context.Context, work *plan, index int) (reason string, progressError error) {
	test := &work.run.Tests[index]
	ctx, cancel := context.WithTimeout(parent, test.Definition.Timeout)
	defer cancel()
	start := time.Now()
	test.StartedAt, test.State = start.UTC(), Running
	defer func() { test.CompletedAt, test.Duration = time.Now().UTC(), time.Since(start) }()
	snapshot := work.baseline
	faultsObserved := make(map[string]bool)
	outcome := Passed
	for i, step := range test.Definition.Steps {
		if ctx.Err() != nil {
			test.State, reason = stopped(ctx.Err())
			return reason, nil
		}
		stepStart := time.Now()
		result := StepResult{Index: i, Kind: step.Kind, State: Passed}
		switch step.Kind {
		case "activate":
			snapshot = work.active[index]
		case "deactivate":
			snapshot = work.baseline
		case "wait":
			if err := wait(ctx, step.Wait); err != nil {
				result.State, result.Reason = stopped(err)
			}
		default:
			result = r.httpStep(ctx, test, snapshot, step, i, faultsObserved)
		}
		result.Duration = time.Since(stepStart)
		test.Steps = append(test.Steps, result)
		outcome = mergeState(outcome, result.State)
		if err := r.save(work.run); err != nil {
			test.State = ExecutionError
			if errors.Is(err, ErrReportTooLarge) {
				// Finalize with the progress that already fit in storage.
				test.Steps = test.Steps[:len(test.Steps)-1]
				return ReportSizeLimitReason, err
			}
			return "progress_write_failed", err
		}
		if result.State == Cancelled || result.State == TimedOut || result.State == ExecutionError {
			test.State = result.State
			return result.Reason, nil
		}
	}
	test.State = outcome
	if outcome == Failed {
		return "assertion_failed", nil
	}
	if outcome == Inconclusive {
		return "insufficient_evidence", nil
	}
	return "", nil
}

func (r *Runner) save(run Run) error {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	return r.store.SaveRun(ctx, run)
}

func (r *Runner) publish(run Run) {
	if r.recent != nil {
		r.recent.RecordRun(telemetry.RunChange{ID: run.ID, Suite: run.Suite, State: string(run.State)})
	}
}

func stopped(err error) (State, string) {
	if errors.Is(err, context.DeadlineExceeded) {
		return TimedOut, "deadline_exceeded"
	}
	return Cancelled, "cancelled"
}

func mergeState(a, b State) State {
	order := []State{Passed, Inconclusive, Failed, ExecutionError, TimedOut, Cancelled}
	if slices.Index(order, b) > slices.Index(order, a) {
		return b
	}
	return a
}

func wait(ctx context.Context, d time.Duration) error {
	if d == 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
