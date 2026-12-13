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

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

func TestVerifiedIntentExecution(t *testing.T) {
	for _, trial := range []struct {
		name                                 string
		faultRequests                        int
		missFault, omitRecovery, badUpstream bool
		faultStatus, recoveryStatus          int
		fault, recovered, outcome            State
	}{
		{name: "verified", faultRequests: 1, fault: Passed, recovered: Passed, outcome: Passed},
		{name: "sampled", faultRequests: 10, fault: Passed, recovered: Passed, outcome: Passed},
		{name: "absent fault on forwarded request", faultRequests: 1, missFault: true, fault: Failed, recovered: Inconclusive, outcome: Failed},
		{name: "missing propagation", fault: Inconclusive, recovered: Inconclusive, outcome: Inconclusive},
		{name: "incomplete capture", faultRequests: proxy.MaxObservationEvents + 1, fault: Inconclusive, recovered: Inconclusive, outcome: Inconclusive},
		{name: "missing recovery observation", faultRequests: 1, omitRecovery: true, fault: Passed, recovered: Inconclusive, outcome: Inconclusive},
		{name: "unhealthy dependency on recovery", faultRequests: 1, badUpstream: true, fault: Passed, recovered: Inconclusive, outcome: Inconclusive},
		{name: "failed application assertion with missing propagation", faultStatus: 500, fault: Inconclusive, recovered: Inconclusive, outcome: Failed},
		{name: "failed recovery status with missing recovery observation", faultRequests: 1, omitRecovery: true, recoveryStatus: 500,
			fault: Passed, recovered: Failed, outcome: Failed},
	} {
		t.Run(trial.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(proxy.ContextHeader) != "" {
					t.Error("scoped capability reached the upstream")
				}
				if r.URL.Path == "/unhealthy" {
					w.WriteHeader(http.StatusBadGateway)
				}
			}))
			defer upstream.Close()
			memory := &memoryRuns{}
			runner, handler, _ := runnerFixture(t, memory)
			capture := runner.capture
			runner.capture = func() (config.Document, uint64) {
				document, revision := capture()
				document.Services[0].Upstream = upstream.URL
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
					if trial.faultStatus != 0 {
						status = trial.faultStatus
					}
				case "/recovery":
					if trial.omitRecovery {
						requests = 0
					}
					if trial.badUpstream {
						path = "/bank/unhealthy"
					}
					if trial.recoveryStatus != 0 {
						status = trial.recoveryStatus
					}
				}
				for range requests {
					hit := httptest.NewRequestWithContext(request.Context(), http.MethodGet, path, nil)
					hit.Header.Set(proxy.ContextHeader, lastToken)
					handler.ServeHTTP(httptest.NewRecorder(), hit)
				}
				return response(status, "private-response-marker"), nil
			})
			if _, err := runner.Start(t.Context(), SuiteRecord{Suite: suite, Revision: 1}, test.ID); err != nil {
				t.Fatal(err)
			}
			waitDone(t, runner)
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
				faultStep.Assertions[0].Reason != "incomplete_proxy_observation") {
				t.Fatalf("capture gap did not explain inconclusive result: %+v", faultStep)
			}
			if lastToken == "" || strings.Contains(string(memory.raw), lastToken) ||
				strings.Contains(string(memory.raw), "private-response-marker") {
				t.Fatal("run record included private execution material or no capability was issued")
			}
		})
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
	for _, invalid := range []string{`""`, "null", `"typo"`} {
		var direct Test
		if err := json.Unmarshal([]byte(`{"intent":`+invalid+`}`), &direct, config.JSONOptions()); err == nil {
			t.Errorf("JSON accepted invalid explicit intent %s", invalid)
		}
		source := strings.Replace(string(fixture), "    scenario: banking-outage\n", "    scenario: banking-outage\n    intent: "+invalid+"\n", 1)
		if _, err := ParseSuite(strings.NewReader(source)); !errors.Is(err, ErrInvalid) {
			t.Errorf("YAML did not reject invalid explicit intent %s: %v", invalid, err)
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
