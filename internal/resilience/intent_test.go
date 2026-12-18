package resilience

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

func TestVerifiedIntentExecution(t *testing.T) {
	for _, trial := range []struct {
		name                        string
		faultRequests               int
		missFault, omitRecovery     bool
		dependencyStatus            int
		wrongService, pending       bool
		faultStatus, recoveryStatus int
		fault, recovered, outcome   State
	}{
		{name: "verified", faultRequests: 1, fault: Passed, recovered: Passed, outcome: Passed},
		{name: "sampled", faultRequests: 10, fault: Passed, recovered: Passed, outcome: Passed},
		{name: "absent fault on forwarded request", faultRequests: 1, missFault: true, fault: Failed, recovered: Inconclusive, outcome: Failed},
		{name: "missing propagation", fault: Inconclusive, recovered: Inconclusive, outcome: Inconclusive},
		{name: "wrong service", faultRequests: 1, wrongService: true, fault: Inconclusive, recovered: Inconclusive, outcome: Inconclusive},
		{name: "incomplete capture", faultRequests: proxy.MaxObservationEvents + 1, fault: Inconclusive, recovered: Inconclusive, outcome: Inconclusive},
		{name: "pending at close", faultRequests: 1, pending: true, fault: Inconclusive, recovered: Inconclusive, outcome: Inconclusive},
		{name: "missing recovery observation", faultRequests: 1, omitRecovery: true, fault: Passed, recovered: Inconclusive, outcome: Inconclusive},
		{name: "redirect on recovery", faultRequests: 1, dependencyStatus: 302, fault: Passed, recovered: Passed, outcome: Passed},
		{name: "rate limited on recovery", faultRequests: 1, dependencyStatus: 429, fault: Passed, recovered: Passed, outcome: Passed},
		{name: "last non-5xx on recovery", faultRequests: 1, dependencyStatus: 499, fault: Passed, recovered: Passed, outcome: Passed},
		{name: "first 5xx on recovery", faultRequests: 1, dependencyStatus: 500, fault: Passed, recovered: Inconclusive, outcome: Inconclusive},
		{name: "unhealthy dependency on recovery", faultRequests: 1, dependencyStatus: 502, fault: Passed, recovered: Inconclusive, outcome: Inconclusive},
		{name: "failed application assertion with missing propagation", faultStatus: 500, fault: Inconclusive, recovered: Inconclusive, outcome: Failed},
		{name: "failed recovery status with missing recovery observation", faultRequests: 1, omitRecovery: true, recoveryStatus: 500,
			fault: Passed, recovered: Failed, outcome: Failed},
	} {
		t.Run(trial.name, func(t *testing.T) {
			entered := make(chan struct{}, 1)
			finished := make(chan struct{})
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(proxy.ContextHeader) != "" {
					t.Error("scoped capability reached the upstream")
				}
				if r.URL.Path == "/recovery" {
					w.WriteHeader(trial.dependencyStatus)
				}
				if r.URL.Path == "/pending" {
					entered <- struct{}{}
					select {
					case <-r.Context().Done():
					case <-time.After(3 * time.Second):
					}
				}
			}))
			defer upstream.Close()
			memory := &memoryRuns{}
			runner, handler, _ := runnerFixture(t, memory)
			capture := runner.capture
			runner.capture = func() (config.Document, uint64) {
				document, revision := capture()
				document.Services[0].Upstream = upstream.URL
				document.Services = append(document.Services, config.ServiceDefinition{Name: "other", Route: "/other", Upstream: upstream.URL})
				if trial.missFault {
					document.Scenarios[0].Rules[0].Match.Path = "/other-path"
				}
				return document, revision
			}
			suite := testPlan(t)
			test := &suite.Tests[1]
			test.Intent = IntentVerified
			test.Steps[0].Path = "/baseline"
			test.Steps[2].Path = "/fault"
			test.Steps[2].Assertions[1].Status = 200
			test.Steps[4].Path = "/recovery"
			var lastToken string
			runner.http.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
				lastToken = request.Header.Get(proxy.ContextHeader)
				requests, status, path := 1, http.StatusOK, "/bank/balance"
				switch request.URL.Path {
				case "/fault":
					requests = trial.faultRequests
					if trial.wrongService {
						path = "/other/balance"
					}
					if trial.pending {
						token := lastToken
						go func() {
							defer close(finished)
							hit := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/other/pending", nil)
							hit.Header.Set(proxy.ContextHeader, token)
							handler.ServeHTTP(httptest.NewRecorder(), hit)
						}()
						select {
						case <-entered:
						case <-time.After(time.Second):
							return nil, errors.New("pending dependency did not reach the upstream")
						}
					}
					if trial.faultStatus != 0 {
						status = trial.faultStatus
					}
				case "/recovery":
					if trial.omitRecovery {
						requests = 0
					}
					if trial.dependencyStatus != 0 {
						path = "/bank/recovery"
					}
					if trial.recoveryStatus != 0 {
						status = trial.recoveryStatus
					}
				}
				for range requests {
					hit := httptest.NewRequestWithContext(request.Context(), http.MethodGet, path+"?token=synthetic-secret-query", nil)
					hit.Header.Set(proxy.ContextHeader, lastToken)
					hit.Header.Set("Authorization", "Bearer synthetic-secret-header")
					handler.ServeHTTP(httptest.NewRecorder(), hit)
				}
				return response(status, "private-response-marker"), nil
			})
			if _, err := runner.Start(t.Context(), SuiteRecord{Suite: suite, Revision: 1}, test.ID); err != nil {
				t.Fatal(err)
			}
			waitDone(t, runner)
			if trial.pending {
				select {
				case <-finished:
				case <-time.After(time.Second):
					t.Fatal("late dependency work did not stop when the capture closed")
				}
			}
			run := memory.read(t)
			recorded := run.Tests[0]
			faultStep, recoveryStep := recorded.Steps[2], recorded.Steps[4]
			if run.State != trial.outcome || recorded.State != trial.outcome || recorded.Intent != IntentVerified ||
				run.Cleanup != "released" || faultStep.Assertions[0].State != trial.fault || recoveryStep.Assertions[0].State != trial.recovered {
				t.Fatalf("run=%s cleanup=%s case=%s intent=%s fault=%+v recovery=%+v", run.State, run.Cleanup,
					recorded.State, recorded.Intent, faultStep.Assertions[0], recoveryStep.Assertions[0])
			}
			if trial.name == "sampled" && (!slices.Contains(faultStep.Evidence.Limitations, ReportSamplesTruncated) ||
				faultStep.Evidence.Correlated != trial.faultRequests || slices.Contains(faultStep.Evidence.Limitations, "proxy_observation_gap")) {
				t.Fatalf("sample reduction changed captured evidence: %+v", faultStep.Evidence)
			}
			if trial.name == "incomplete capture" && (!slices.Contains(faultStep.Evidence.Limitations, "proxy_observation_gap") ||
				faultStep.Assertions[0].Reason != DiagnosticIncompleteCapture || faultStep.Evidence.Capture == nil ||
				faultStep.Evidence.Capture.Overflow != 1 || faultStep.Evidence.Capture.Pending != 0) {
				t.Fatalf("capture gap did not explain inconclusive result: %+v", faultStep)
			}
			var wantDiagnostic string
			switch trial.name {
			case "verified":
				if len(faultStep.Evidence.Diagnostics)+len(recoveryStep.Evidence.Diagnostics) != 0 {
					t.Fatalf("complete successful steps have unexpected diagnostics: %+v %+v", faultStep.Evidence, recoveryStep.Evidence)
				}
			case "sampled":
				wantDiagnostic = ReportSamplesTruncated
				if faultStep.Evidence.Capture != nil {
					t.Fatalf("sampling was treated as incomplete capture: %+v", faultStep.Evidence)
				}
			case "absent fault on forwarded request":
				wantDiagnostic = DiagnosticAbsentFault
			case "missing propagation":
				wantDiagnostic = DiagnosticMissingAttribution
			case "wrong service":
				wantDiagnostic = DiagnosticUnexpectedService
			case "incomplete capture":
				wantDiagnostic = DiagnosticObservationOverflow
			case "pending at close":
				wantDiagnostic = DiagnosticPendingCompletions
				if gap := faultStep.Evidence.Capture; gap == nil || gap.Pending != 1 || gap.Overflow != 0 {
					t.Fatalf("unexpected capture at close: %+v", gap)
				}
			case "missing recovery observation", "first 5xx on recovery", "unhealthy dependency on recovery", "failed recovery status with missing recovery observation":
				if !slices.ContainsFunc(recoveryStep.Evidence.Diagnostics, func(item ObservationDiagnostic) bool {
					return item.Code == DiagnosticMissingRecovery && item.ExpectedService == "bank"
				}) {
					t.Fatalf("recovery evidence lacks a service diagnosis: %+v", recoveryStep.Evidence)
				}
			}
			if wantDiagnostic != "" {
				index := slices.IndexFunc(faultStep.Evidence.Diagnostics, func(item ObservationDiagnostic) bool { return item.Code == wantDiagnostic })
				if index < 0 {
					t.Fatalf("fault diagnostics = %+v, want %s", faultStep.Evidence.Diagnostics, wantDiagnostic)
				}
				item := faultStep.Evidence.Diagnostics[index]
				if wantDiagnostic == DiagnosticUnexpectedService && (item.ObservedService != "other" || item.ExpectedService != "bank" ||
					item.ExpectedServiceObservations == nil || *item.ExpectedServiceObservations != 0) {
					t.Fatalf("wrong-service observation lacks concrete evidence: %+v", item)
				}
				if wantDiagnostic == DiagnosticAbsentFault && (item.ExpectedFault != "http_error" || item.ExpectedService != "bank" ||
					item.ExpectedServiceObservations == nil || *item.ExpectedServiceObservations != 1) {
					t.Fatalf("missing fault diagnosis lacks observed counts: %+v", item)
				}
				if !slices.ContainsFunc(run.DiagnosticGuidance, func(item DiagnosticHelp) bool {
					return item.Code == wantDiagnostic && item.Guidance != ""
				}) {
					t.Fatalf("run has no guidance for %s", wantDiagnostic)
				}
			}
			if lastToken == "" || strings.Contains(string(memory.raw), lastToken) ||
				strings.Contains(string(memory.raw), "private-response-marker") || strings.Contains(string(memory.raw), "synthetic-secret") {
				t.Fatal("run record included private execution material or no capability was issued")
			}
		})
	}
}

func TestLegacyFaultDiagnosticWithOnlyOverload(t *testing.T) {
	data := assertions{exchange: exchange{events: []proxy.Observation{
		{Request: telemetry.Event{Service: "bank", Outcome: telemetry.Overloaded}},
	}}}
	assertion := Assertion{Type: "fault_injected", Service: "bank", Fault: "http_error"}
	result := data.evaluate(0, assertion)
	var evidence Evidence
	data.diagnose(&evidence, Step{Assertions: []Assertion{assertion}}, []AssertionResult{result}, "bank")
	if result.State != Failed || len(evidence.Diagnostics) != 1 || evidence.Diagnostics[0].Code != DiagnosticInsufficientFault {
		t.Fatalf("legacy result = %+v, diagnostics = %+v", result, evidence.Diagnostics)
	}
}

func TestCaseIntentValidation(t *testing.T) {
	for _, input := range []struct {
		name   string
		change func(*Test)
		want   string
	}{
		{"verified", func(test *Test) { test.Intent = IntentVerified }, ""},
		{"legacy defaults", func(test *Test) { test.Steps[2].Assertions = test.Steps[0].Assertions }, ""},
		{"wrong intent", func(test *Test) { test.Intent = "other" }, "intent must"},
		{"verified without paired application assertion", func(test *Test) {
			test.Intent = IntentVerified
			test.Steps[2].Assertions = test.Steps[2].Assertions[:1]
		}, "same active request"},
		{"verified faults outside activation", func(test *Test) {
			test.Intent = IntentVerified
			test.Steps[0].Assertions = test.Steps[2].Assertions
		}, "active request step"},
		{"verified without recovery", func(test *Test) {
			test.Intent = IntentVerified
			test.Steps[4].Assertions = test.Steps[0].Assertions
		}, "final verify"},
		{"verified wrong dependency", func(test *Test) {
			test.Intent = IntentVerified
			test.Steps[2].Assertions[0].Service = "other"
		}, "scenario's service"},
		{"application-only without a scenario", func(test *Test) {
			test.Intent, test.Scenario = IntentApplicationOnly, ""
			direct := test.Steps[0]
			direct.Kind = "request"
			test.Steps = []Step{direct}
		}, ""},
		{"application-only plan with a dependency assertion", func(test *Test) {
			test.Intent = IntentApplicationOnly
		}, "application assertions only"},
		{"application-only plan with unconfigured activation", func(test *Test) {
			test.Intent, test.Scenario = IntentApplicationOnly, ""
		}, "only request steps"},
		{"legacy without a scenario", func(test *Test) { test.Scenario = "" }, "scenario must"},
	} {
		t.Run(input.name, func(t *testing.T) {
			suite := testPlan(t)
			suite.Tests = suite.Tests[1:]
			input.change(&suite.Tests[0])
			runner, _, _ := runnerFixture(t, &memoryRuns{})
			document, _ := runner.capture()
			document.Services = append(document.Services, config.ServiceDefinition{Name: "other", Route: "/other", Upstream: "http://127.0.0.1:18084"})
			err := ValidateSuite(suite, document, runner.targets)
			if input.want == "" && err != nil || input.want != "" && (err == nil || !strings.Contains(err.Error(), input.want)) {
				t.Fatalf("validation error = %v, want %q", err, input.want)
			}
		})
	}
}

func TestExplicitCaseIntentCannotBecomeImplicitLegacy(t *testing.T) {
	fixture, err := os.ReadFile("../../examples/resilience/suite.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const marker = "    scenario: banking-outage"
	legacy := strings.ReplaceAll(string(fixture), "\r\n", "\n")
	if !strings.Contains(legacy, marker) {
		t.Fatal("banking scenario missing from the legacy fixture")
	}
	for _, invalid := range []string{`""`, "null", `"typo"`} {
		var direct Test
		if err := json.Unmarshal([]byte(`{"intent":`+invalid+`}`), &direct, config.JSONOptions()); err == nil {
			t.Errorf("JSON accepted invalid explicit intent %s", invalid)
		}
		source := strings.Replace(legacy, marker, marker+"\n    intent: "+invalid, 1)
		for _, ending := range []string{"\n", "\r\n"} {
			input := strings.ReplaceAll(source, "\n", ending)
			if _, err := ParseSuite(strings.NewReader(input)); !errors.Is(err, ErrInvalid) {
				t.Errorf("YAML with %q line endings did not reject invalid explicit intent %s: %v", ending, invalid, err)
			}
		}
	}
}

func TestInterruptedExpectedSyntheticFaultIsInconclusive(t *testing.T) {
	data := assertions{verifiedService: "bank", exchange: exchange{events: []proxy.Observation{
		{Request: telemetry.Event{Service: "bank", Forwarded: true}},
		{Request: telemetry.Event{Service: "bank", Fault: "http_error", Outcome: telemetry.Interrupted}},
	}}}
	result := data.evaluate(0, Assertion{Type: "fault_injected", Service: "bank", Fault: "http_error"})
	if result.State != Inconclusive || result.Reason != "insufficient_fault_evidence" ||
		result.ObservedCount == nil || *result.ObservedCount != 2 {
		t.Fatalf("interrupted fault response established the wrong result: %+v", result)
	}
}
