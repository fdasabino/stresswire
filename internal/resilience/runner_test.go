package resilience

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type memoryRuns struct {
	mu           sync.Mutex
	raw          []byte
	failFinal    bool
	reportTooBig func(Run) bool
}

func (s *memoryRuns) EnqueueRun(ctx context.Context, run *Run) error {
	run.ID = 1
	return s.SaveRun(ctx, *run)
}

func (s *memoryRuns) SaveRun(_ context.Context, run Run) error {
	if s.reportTooBig != nil && s.reportTooBig(run) {
		return ErrReportTooLarge
	}
	if s.failFinal && run.State != Queued && run.State != Running {
		return errors.New("synthetic terminal write failure")
	}
	raw, err := json.Marshal(run, config.JSONOptions())
	s.mu.Lock()
	s.raw = raw
	s.mu.Unlock()
	return err
}

func (s *memoryRuns) read(t *testing.T) Run {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	var run Run
	if err := json.Unmarshal(s.raw, &run, config.JSONOptions()); err != nil {
		t.Fatal(err)
	}
	return run
}

func testPlan(t *testing.T) Suite {
	t.Helper()
	file, err := os.Open("../../examples/resilience/suite.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	suite, err := ParseSuite(file)
	if err != nil {
		t.Fatal(err)
	}
	return suite
}

func runnerFixture(t *testing.T, memory *memoryRuns) (*Runner, *proxy.Handler, *telemetry.Recent) {
	t.Helper()
	doc, err := config.ParseDocument(strings.NewReader(`
services:
- {name: bank, route: /bank, upstream: 'http://127.0.0.1:18083'}
scenarios:
- name: banking-outage
  service: bank
  enabled: true
  rules: [{fault: {type: http_error, status: 503}}]
`))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := doc.Compile(true)
	if err != nil {
		t.Fatal(err)
	}
	recent := &telemetry.Recent{}
	handler := proxy.New(cfg, telemetry.NewWithEvents(nil, recent))
	handler.Publish(handler.Prepare(cfg, 6))
	t.Cleanup(handler.CloseIdleConnections)
	runner := NewRunner(t.Context(), memory, handler, func() (config.Document, uint64) { return doc, 6 },
		map[string]url.URL{"account-application": {Scheme: "http", Host: "127.0.0.1:28091"}}, recent, nil)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := runner.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	return runner, handler, recent
}

func response(status int, content string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(content)), Header: make(http.Header)}
}

func waitDone(t *testing.T, runner *Runner) {
	t.Helper()
	runner.mu.Lock()
	job := runner.active
	runner.mu.Unlock()
	if job == nil {
		return
	}
	select {
	case <-job.done:
	case <-time.After(3 * time.Second):
		t.Fatal("run did not complete")
	}
}

func TestRunCorrelatesPrivateFaultAndEvaluatesApplicationSeparately(t *testing.T) {
	memory := &memoryRuns{}
	runner, handler, recent := runnerFixture(t, memory)
	suite := testPlan(t)
	test := &suite.Tests[1]
	test.Steps[4].Assertions = []Assertion{{Type: "json_equals", Pointer: "/mode", ValueJSON: `"live"`}}
	entered := make(chan string, 1)
	release := make(chan struct{})
	var call int
	runner.http.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		call++
		token := request.Header.Get(proxy.ContextHeader)
		if call == 2 {
			entered <- token
			select {
			case <-request.Context().Done():
				return nil, request.Context().Err()
			case <-release:
			}
			hit := httptest.NewRequest(http.MethodGet, "/bank/balance?secret=synthetic-secret", nil)
			hit.Header.Set(proxy.ContextHeader, token)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, hit)
			if recorder.Code != 503 {
				return nil, errors.New("private scenario did not inject")
			}
			return response(http.StatusOK, `{"mode":"fallback","data":"private-response-marker"}`), nil
		}
		return response(http.StatusOK, `{"mode":"live"}`), nil
	})
	record := SuiteRecord{Suite: suite, Revision: 8}
	if _, err := runner.Start(t.Context(), record, test.ID); err != nil {
		t.Fatal(err)
	}
	var token string
	select {
	case token = <-entered:
	case <-time.After(time.Second):
		t.Fatal("application request not dispatched")
	}
	if _, err := runner.Start(t.Context(), record, test.ID); !errors.Is(err, ErrCapacity) {
		t.Fatalf("concurrent admission: %v", err)
	}
	// The operator publishes a different activation and removes the live
	// service while this run has already captured its older private snapshot.
	handler.Publish(handler.Prepare(config.Config{}, 7))
	live := httptest.NewRecorder()
	handler.ServeHTTP(live, httptest.NewRequest("GET", "/bank/balance", nil))
	if live.Code != http.StatusNotFound {
		t.Fatalf("private configuration leaked to normal requests: %d", live.Code)
	}
	close(release)
	waitDone(t, runner)
	run := memory.read(t)
	request := run.Tests[0].Steps[2]
	if run.State != Failed || run.Cleanup != "released" || run.CatalogRevision != 6 ||
		request.Assertions[0].State != Passed || request.Assertions[1].State != Failed || request.Evidence.Correlated != 1 {
		t.Fatalf("incorrect attribution or outcome: %+v", run)
	}
	if strings.Contains(string(memory.raw), "private-response-marker") || strings.Contains(string(memory.raw), token) ||
		strings.Contains(string(memory.raw), "synthetic-secret") {
		t.Fatal("unredacted execution material persisted")
	}
	stale := httptest.NewRequest("GET", "/bank/balance", nil)
	stale.Header.Set(proxy.ContextHeader, token)
	refused := httptest.NewRecorder()
	handler.ServeHTTP(refused, stale)
	if refused.Code != 403 {
		t.Fatalf("reused context received %d", refused.Code)
	}
	page := recent.Read(0, 100)
	if page.Items[0].Run.State != "queued" || page.Items[len(page.Items)-2].Run.State != "failed" {
		t.Fatal("expected queued and terminal audit events")
	}
}

func TestRunCancellationTimeoutAndMissingEvidence(t *testing.T) {
	for _, scenario := range []struct {
		name  string
		state State
	}{
		{"cancelled", Cancelled}, {"timed-out", TimedOut}, {"missing-evidence", Inconclusive}, {"terminal-write", Passed},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			memory := &memoryRuns{failFinal: scenario.name == "terminal-write"}
			runner, _, _ := runnerFixture(t, memory)
			plan := testPlan(t)
			test := &plan.Tests[1]
			test.Steps[2].Assertions = []Assertion{{Type: "fault_injected", Service: "bank", Fault: "http_error"}}
			test.Steps[4].Assertions = []Assertion{{Type: "status_equals", Status: 200}}
			if scenario.state == TimedOut {
				test.Steps[0].Timeout = 30 * time.Millisecond
			}
			entered := make(chan struct{}, 4)
			runner.http.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
				entered <- struct{}{}
				if scenario.state == Cancelled || scenario.state == TimedOut {
					<-request.Context().Done()
					return nil, request.Context().Err()
				}
				return response(200, `{"mode":"fallback"}`), nil
			})
			id, err := runner.Start(t.Context(), SuiteRecord{Suite: plan, Revision: 1}, test.ID)
			if err != nil {
				t.Fatal(err)
			}
			if scenario.state == Cancelled {
				select {
				case <-entered:
				case <-time.After(time.Second):
					t.Fatal("application request not dispatched")
				}
				if !runner.Cancel(id) {
					t.Fatal("active run not cancelled")
				}
			}
			waitDone(t, runner)
			if memory.failFinal {
				if !runner.NeedsRecovery(id) {
					t.Fatal("missing recovery requirement after terminal write failed")
				}
			} else if run := memory.read(t); run.State != scenario.state || run.Cleanup != "released" {
				t.Fatalf("run state = %s cleanup=%s", run.State, run.Cleanup)
			}
		})
	}
}

func TestRunReportSizeFailureReleasesSlot(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		name := "progress"
		if terminal {
			name = "terminal"
		}
		t.Run(name, func(t *testing.T) {
			memory := &memoryRuns{}
			runner, _, _ := runnerFixture(t, memory)
			suite := testPlan(t)
			test := &suite.Tests[1]
			for i := range test.Steps {
				if len(test.Steps[i].Assertions) > 0 {
					test.Steps[i].Assertions = []Assertion{{Type: "status_equals", Status: 200}}
				}
			}
			runner.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				return response(200, ""), nil
			})
			memory.reportTooBig = func(run Run) bool {
				if terminal {
					return run.State == Passed
				}
				return run.State == Running && len(run.Tests[0].Steps) > 1
			}
			record := SuiteRecord{Suite: suite, Revision: 1}
			id, err := runner.Start(t.Context(), record, test.ID)
			if err != nil {
				t.Fatal(err)
			}
			waitDone(t, runner)
			run := memory.read(t)
			if runner.NeedsRecovery(id) || run.State != ExecutionError || run.Reason != ReportSizeLimitReason || run.Cleanup != "released" {
				t.Fatalf("report size failure was not finalized: state=%s reason=%s cleanup=%s", run.State, run.Reason, run.Cleanup)
			}
			if terminal {
				if len(run.Tests) != 1 || run.Tests[0].Definition.ID != test.ID ||
					run.Tests[0].State != ExecutionError || len(run.Tests[0].Steps) != 0 {
					t.Fatal("terminal fallback did not retain the case definition without oversized results")
				}
			} else if len(run.Tests) != 1 || len(run.Tests[0].Steps) != 1 || run.Tests[0].Steps[0].Assertions[0].State != Passed {
				t.Fatal("progress size failure lost the previously recorded assertion")
			}
			memory.reportTooBig = nil
			if _, err := runner.Start(t.Context(), record, test.ID); err != nil {
				t.Fatalf("could not admit subsequent run: %v", err)
			}
			waitDone(t, runner)
			if got := memory.read(t).State; got != Passed {
				t.Fatalf("subsequent run: %s", got)
			}
		})
	}
}

func TestTargetAndJSONAssertionValidation(t *testing.T) {
	for _, raw := range []string{"file:///etc/hosts", "http://name:secret@localhost/", "https://localhost/?secret=1", "http://localhost/%2fevil", "http://localhost/a/../b"} {
		value := "version: 1\ntargets: [{id: app, base_url: '" + raw + "'}]"
		if _, err := ParseTargets(strings.NewReader(value)); err == nil {
			t.Fatal("accepted target", raw)
		}
	}
	body := []byte(`{"a/b":{"~thing":[1,null,"\\u0041"]}}`)
	eval := assertions{exchange: exchange{body: body}}
	for _, test := range []struct {
		assertion Assertion
		state     State
	}{
		{Assertion{Type: "json_exists", Pointer: "/a~1b/~0thing/1"}, Passed},
		{Assertion{Type: "json_equals", Pointer: "/a~1b/~0thing/1", ValueJSON: "null"}, Passed},
		{Assertion{Type: "json_equals", Pointer: "/a~1b/~0thing/0", ValueJSON: "2"}, Failed},
		{Assertion{Type: "json_exists", Pointer: "/a~1b/~0thing/01"}, Failed},
	} {
		if got := eval.evaluate(0, test.assertion); got.State != test.state {
			t.Fatalf("assertion %+v: %s", test.assertion, got.State)
		}
	}
}

func TestProxyAssertionsKeepFaultAndUpstreamErrorIndependent(t *testing.T) {
	start := time.Now()
	eval := assertions{exchange: exchange{
		start: start,
		events: []proxy.Observation{{
			Request: telemetry.Event{Service: "bank", Fault: "latency", Forwarded: true, UpstreamError: true},
			FaultAt: start.Add(40 * time.Millisecond), UpstreamResponded: true,
		}},
	}}
	for _, check := range []struct {
		assertion Assertion
		want      State
	}{
		{Assertion{Type: "upstream_error", Service: "bank"}, Passed},
		{Assertion{Type: "fault_injected", Service: "bank", Fault: "latency"}, Passed},
		{Assertion{Type: "fault_injected", Service: "bank", Fault: "http_error"}, Failed},
		{Assertion{Type: "fault_within", Service: "bank", Fault: "latency", Threshold: 40 * time.Millisecond}, Passed},
		{Assertion{Type: "fault_within", Service: "bank", Fault: "latency", Threshold: 30 * time.Millisecond}, Failed},
		{Assertion{Type: "upstream_error", Service: "other"}, Inconclusive},
	} {
		if got := eval.evaluate(0, check.assertion); got.State != check.want {
			t.Fatalf("%+v = %s want %s", check.assertion, got.State, check.want)
		}
	}
	eval.incomplete = true
	result := eval.evaluate(0, Assertion{Type: "requests_max", Service: "bank", Count: new(1)})
	if result.State != Inconclusive || result.Reason != "incomplete_proxy_observation" {
		t.Fatalf("overflowed evidence passed an upper bound: %+v", result)
	}
}

func FuzzParseSuite(f *testing.F) {
	if example, err := os.ReadFile("../../examples/resilience/suite.yaml"); err == nil {
		f.Add(string(example))
	}
	f.Add("version: 1\nid: test\ntests: []")
	f.Add("version: 1\nversion: 2\nid: invalid")
	f.Fuzz(func(t *testing.T, input string) {
		suite, err := ParseSuite(strings.NewReader(input))
		if err == nil {
			if err := suite.Validate(); err != nil {
				t.Fatal(err)
			}
		}
	})
}
