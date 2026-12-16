package management

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"encoding/xml"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/resilience"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

func TestOpenAPIResilience(t *testing.T) {
	raw, err := os.ReadFile("../../docs/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract schemaMap
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	paths := contract["paths"].(schemaMap)
	f := newAPIFixture(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(upstream.Close)
	f.expect(t, 201, "POST", "/services", strings.Replace(testService, "http://127.0.0.1:9000", upstream.URL, 1), "application/json", etag(1))
	f.expect(t, 201, "POST", "/scenarios", testScenario, "application/json", etag(2))
	view := f.api.control.View()
	cfg, err := view.Document.Compile(true)
	if err != nil {
		t.Fatal(err)
	}
	handler := proxy.New(cfg, f.api.recorder)
	t.Cleanup(handler.CloseIdleConnections)
	releaseTraffic := make(chan struct{})
	application := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/closure-evidence" {
			select {
			case <-releaseTraffic:
			case <-r.Context().Done():
				return
			}
			dependency := httptest.NewRequest("GET", "/bank/path-marker?query-marker=1", nil)
			dependency.Header.Set(proxy.ContextHeader, r.Header.Get(proxy.ContextHeader))
			dependency.Header.Set("Authorization", "Bearer header-marker")
			out := httptest.NewRecorder()
			handler.ServeHTTP(out, dependency)
			if out.Code != http.StatusNoContent {
				t.Errorf("synthetic dependency returned %d", out.Code)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Test-Mode", "fallback")
		_, _ = w.Write([]byte(`{"mode":"live","balance":40}`))
	}))
	t.Cleanup(application.Close)
	target, err := url.Parse(application.URL)
	if err != nil {
		t.Fatal(err)
	}
	runner := resilience.NewRunner(t.Context(), f.store, handler,
		func() (config.Document, uint64) { return view.Document, view.Revision.ID },
		map[string]url.URL{"account-application": *target}, f.api.recent, nil)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := runner.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	f.api.MountResilience(f.store, runner)
	yaml, err := os.ReadFile("../../examples/resilience/suite.yaml")
	if err != nil {
		t.Fatal(err)
	}
	yaml = bytes.ReplaceAll(yaml, []byte("banking-outage"), []byte("delay"))
	original, err := resilience.ParseSuite(bytes.NewReader(yaml))
	if err != nil {
		t.Fatal(err)
	}
	encode := func(value any) string {
		body, err := jsonv2.Marshal(value, config.JSONOptions())
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	seen := map[string]bool{}
	check := func(status int, method, path, template, body, media, tag string) (string, string) {
		t.Helper()
		key := strings.ToLower(method)
		seen[key+" "+template] = true
		op := paths[template].(schemaMap)[key].(schemaMap)
		responses := op["responses"].(schemaMap)
		noAuth := createRequest(method, path, body, media, tag)
		noAuth.Header.Del("Authorization")
		denied := f.serve(noAuth)
		if denied.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s bypassed authentication", method, path)
		}
		checkResponse(t, contract, resolve(contract, responses["401"].(schemaMap)), denied.Header(), denied.Body.String())
		got := f.expect(t, status, method, path, body, media, tag)
		if status != http.StatusNoContent {
			checkResponse(t, contract, resolve(contract, responses[strconv.Itoa(status)].(schemaMap)), got.Header(), got.Body.String())
		}
		if body != "" {
			var value any = body
			if media == "application/json" {
				if err := json.Unmarshal([]byte(body), &value); err != nil {
					t.Fatal(err)
				}
			}
			spec := op["requestBody"].(schemaMap)["content"].(schemaMap)[media].(schemaMap)["schema"].(schemaMap)
			if err := checkShape(contract, spec, value); err != nil {
				t.Fatalf("%s %s request: %v", method, path, err)
			}
		}
		return got.Body.String(), got.Header().Get("ETag")
	}
	suite := "/test-suites/" + original.ID
	st := "/test-suites/{id}"
	test := suite + "/tests/fallback-and-recovery"
	const appjson = "application/json"
	const appyaml = "application/yaml"
	check(200, "GET", "/test-targets", "/test-targets", "", "", "")
	check(200, "POST", "/test-definitions/validate", "/test-definitions/validate", string(yaml), appyaml, "")
	_, revision := check(201, "POST", "/test-suites", "/test-suites", encode(original), appjson, "")
	check(200, "GET", "/test-suites", "/test-suites", "", "", "")
	check(200, "GET", suite, st, "", "", "")
	check(200, "GET", suite+"/export", st+"/export", "", "", "")
	_, revision = check(200, "PUT", suite, st, encode(original), appjson, revision)
	f.expect(t, 412, "PUT", suite, encode(original), appjson, suiteTag(1))
	_, revision = check(200, "POST", "/test-definitions/import", "/test-definitions/import", string(yaml), appyaml, revision)
	check(200, "GET", suite+"/tests", st+"/tests", "", "", "")
	check(200, "GET", test, st+"/tests/{test}", "", "", "")
	newTest := original.Tests[0]
	newTest.ID = "copy"
	newTest.Intent, newTest.Scenario = resilience.IntentApplicationOnly, ""
	direct := newTest.Steps[0]
	direct.Kind = "request"
	direct.Assertions = direct.Assertions[:1]
	newTest.Steps = []resilience.Step{direct}
	_, revision = check(200, "POST", suite+"/tests", st+"/tests", encode(newTest), appjson, revision)
	_, revision = check(200, "PUT", suite+"/tests/copy", st+"/tests/{test}", encode(newTest), appjson, revision)
	body, _ := check(202, "POST", test+"/run", st+"/tests/{test}/run", "", "", revision)
	var queued struct {
		Data runReference
	}
	if err := json.Unmarshal([]byte(body), &queued); err != nil {
		t.Fatal(err)
	}
	wait := func(id uint64, state resilience.State) {
		t.Helper()
		end := time.Now().Add(time.Second)
		for time.Now().Before(end) {
			run, err := f.store.Run(t.Context(), id)
			if err == nil && run.State == state {
				// Final persistence can be visible just before the runner releases its slot.
				for runner.Cancel(id) && time.Now().Before(end) {
					time.Sleep(time.Millisecond)
				}
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("run did not reach %s", state)
	}
	wait(queued.Data.ID, resilience.Inconclusive)
	run := "/test-runs/" + strconv.FormatUint(queued.Data.ID, 10)
	rt := "/test-runs/{run}"
	check(200, "GET", run, rt, "", "", "")
	body, _ = check(200, "GET", run+"/report", rt+"/report", "", "", "")
	var report resilience.Run
	if err := jsonv2.Unmarshal([]byte(body), &report, config.JSONOptions()); err != nil {
		t.Fatal(err)
	}
	evidence := report.Tests[0].Steps[2].Evidence
	if evidence == nil || len(evidence.Diagnostics) != 1 || evidence.Diagnostics[0].Code != resilience.DiagnosticMissingAttribution ||
		evidence.Diagnostics[0].ExpectedService != "bank" || len(report.DiagnosticGuidance) == 0 {
		t.Fatalf("API report omitted the missing dependency diagnostic: %+v", evidence)
	}
	session := f.openSession(t).Session
	junitPath := run + "/report/junit"
	xmlBody, _ := check(200, "GET", junitPath, rt+"/report/junit", "", "", "")
	wantXML, err := resilience.JUnit(report)
	var junit struct {
		XMLName xml.Name `xml:"testsuite"`
		Errors  int      `xml:"errors,attr"`
	}
	if err != nil || xmlBody != string(wantXML) || xml.Unmarshal([]byte(xmlBody), &junit) != nil || junit.Errors == 0 {
		t.Fatalf("JUnit does not match the retained inconclusive report: %v", err)
	}
	readAsBrowser := func(path string) {
		t.Helper()
		if got := f.serve(browserRequest("GET", path, "", session)); got.Code != 200 {
			t.Fatalf("same-origin browser GET %s returned %d: %s", path, got.Code, got.Body)
		}
		for _, change := range []func(*http.Request){
			func(r *http.Request) { r.Host = "other.localhost:8082" },
			func(r *http.Request) { r.RemoteAddr = "192.0.2.1:9876" },
			func(r *http.Request) { r.Header.Set("Origin", "http://other.localhost:8082") },
		} {
			request := browserRequest("GET", path, "", session)
			change(request)
			if got := f.serve(request); got.Code != 403 {
				t.Fatalf("browser boundary on GET %s returned %d: %s", path, got.Code, got.Body)
			}
		}
	}
	readAsBrowser(junitPath)
	check(409, "POST", run+"/cancel", rt+"/cancel", "", "", "")
	check(202, "POST", suite+"/run", st+"/run", "", "", revision)
	wait(queued.Data.ID+1, resilience.Failed)
	mixedReport := "/test-runs/" + strconv.FormatUint(queued.Data.ID+1, 10)
	body, _ = check(200, "GET", mixedReport+"/report", rt+"/report", "", "", "")
	var mixed resilience.Run
	if err := jsonv2.Unmarshal([]byte(body), &mixed, config.JSONOptions()); err != nil ||
		len(mixed.Tests) != 3 || mixed.Tests[0].Intent != resilience.IntentLegacy ||
		mixed.Tests[2].Intent != resilience.IntentApplicationOnly || mixed.Tests[2].ScenarioService != "" {
		t.Fatalf("mixed API report has incorrect case classifications: %+v %v", mixed, err)
	}
	history, _ := check(200, "GET", "/test-runs?limit=1", "/test-runs", "", "", "")
	if strings.Contains(history, `"history"`) {
		t.Fatal("omitting view changed the original run list")
	}
	type page struct {
		Data struct {
			Items []resilience.RunSummary `json:"items"`
			Next  uint64                  `json:"next_before"`
		} `json:"data"`
	}
	for _, current := range []struct {
		query   string
		run     resilience.Run
		count   int
		caseID  string
		intents int
		next    uint64
	}{
		{"", mixed, 3, "", 2, mixed.ID},
		{"&before=" + strconv.FormatUint(mixed.ID, 10), report, 1, report.Tests[0].Definition.ID, 1, 0},
	} {
		body, _ := check(200, "GET", "/test-runs?limit=1&view=summary"+current.query, "/test-runs", "", "", "")
		var got page
		if err := jsonv2.Unmarshal([]byte(body), &got, config.JSONOptions()); err != nil {
			t.Fatal(err)
		}
		if len(got.Data.Items) != 1 || got.Data.Items[0].ID != current.run.ID || got.Data.Next != current.next {
			t.Fatalf("incorrect summary page: %s", body)
		}
		counts := map[resilience.State]int{}
		for _, test := range current.run.Tests {
			for _, step := range test.Steps {
				for _, assertion := range step.Assertions {
					counts[assertion.State]++
				}
			}
		}
		summary := got.Data.Items[0].History
		if summary == nil || summary.CaseCount != current.count || summary.CaseID != current.caseID ||
			len(summary.Intents) != current.intents || !summary.StartedAt.Equal(current.run.StartedAt) ||
			!maps.Equal(summary.Assertions, counts) {
			t.Fatalf("incorrect history projection: %s", body)
		}
	}
	check(400, "GET", "/test-runs?view=summary&view=summary", "/test-runs", "", "", "")

	newTest.Steps[0].Path = "/closure-evidence"
	_, revision = check(200, "PUT", suite+"/tests/copy", st+"/tests/{test}", encode(newTest), appjson, revision)
	check(202, "POST", suite+"/tests/copy/run", st+"/tests/{test}/run", "", "", revision)
	trafficRunID := mixed.ID + 1
	trafficRun := "/test-runs/" + strconv.FormatUint(trafficRunID, 10)
	check(409, "GET", trafficRun+"/report/junit", rt+"/report/junit", "", "", "")
	close(releaseTraffic)
	wait(trafficRunID, resilience.Passed)
	saved, err := f.store.Run(t.Context(), trafficRunID)
	if err != nil || len(saved.Tests[0].Steps[0].Evidence.Observations) != 1 {
		t.Fatalf("missing saved proxy observation: %+v (%v)", saved, err)
	}
	requestID := saved.Tests[0].Steps[0].Evidence.Observations[0].RequestID
	lookup := trafficRun + "/traffic/" + strconv.FormatUint(requestID, 10)
	lookupTemplate := rt + "/traffic/{request}"
	traffic, _ := check(200, "GET", lookup, lookupTemplate, "", "", "")
	if !strings.Contains(traffic, `"/bank/[redacted]"`) || strings.Contains(traffic, "-marker") {
		t.Fatalf("incorrect or unredacted lookup: %s", traffic)
	}
	readAsBrowser(lookup)
	unrelated := f.api.recorder.Start()
	f.api.recorder.Record(telemetry.Event{ID: unrelated})
	check(404, "GET", trafficRun+"/traffic/"+strconv.FormatUint(unrelated, 10), lookupTemplate, "", "", "")

	// A replacement process may reuse the same request ID and event sequence.
	recent := &telemetry.Recent{}
	recorder := telemetry.NewWithEvents(nil, recent)
	recorder.Record(telemetry.Event{ID: requestID})
	restarted := New(apiTestHost, apiTestToken, "", f.api.control, recorder, recent, nil)
	newRunner := resilience.NewRunner(t.Context(), f.store, handler, nil, nil, recent, nil)
	restarted.MountResilience(f.store, newRunner)
	restartFixture := apiFixture{api: restarted}
	restartFixture.expect(t, 404, "GET", lookup, "", "", "")
	for range telemetry.EventCapacity {
		f.api.recent.RecordChange(telemetry.Change{})
	}
	check(404, "GET", lookup, lookupTemplate, "", "", "")
	check(200, "GET", trafficRun, rt, "", "", "")
	_, revision = check(200, "DELETE", suite+"/tests/copy", st+"/tests/{test}", "", "", revision)
	check(204, "DELETE", suite, st, "", "", revision)
	check(200, "GET", run+"/report", rt+"/report", "", "", "")
	f.expect(t, 404, "GET", suite, "", "", "")
	for path, entry := range paths {
		if !strings.HasPrefix(path, "/test-") {
			continue
		}
		for method := range entry.(schemaMap) {
			if !seen[method+" "+path] {
				t.Errorf("missing exercise for %s %s", method, path)
			}
		}
	}
}
