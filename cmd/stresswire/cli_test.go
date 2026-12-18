package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/faults"
	"github.com/fdasabino/stresswire/internal/management"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/resilience"
	"go.yaml.in/yaml/v3"
)

func TestPrivateRunError(t *testing.T) {
	expired, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	stopped, stop := context.WithCancel(t.Context())
	stop()
	rollback := fmt.Errorf("commit: %w", sql.ErrTxDone)
	for _, tc := range []struct {
		ctx        context.Context
		err, cause error
	}{
		{expired, rollback, context.DeadlineExceeded},
		{stopped, rollback, context.Canceled},
		{t.Context(), rollback, nil},
		{expired, io.ErrUnexpectedEOF, nil},
		{expired, nil, nil},
	} {
		got := privateRunError(tc.ctx, tc.err)
		if !errors.Is(got, tc.err) || (tc.cause == nil && got != tc.err) || (tc.cause != nil && !errors.Is(got, tc.cause)) {
			t.Errorf("error %v, want %v with cause %v", got, tc.err, tc.cause)
		}
	}
	var explicit cliError
	if !errors.As(privateRunError(expired, cleanupFailure(rollback, io.ErrClosedPipe)), &explicit) || explicit.code != cleanupError {
		t.Fatal("lost cleanup failure")
	}
}

func invoke(t *testing.T, ctx context.Context, args ...string) (exitCode, string, string) {
	t.Helper()
	var out, diagnostics bytes.Buffer
	result := cli(ctx, args, &out, &diagnostics)
	return result, out.String(), diagnostics.String()
}

func TestCLIHelpValidationAndInitialization(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"demo", "init", "start", "status", "ui", "validate", "test", "report", "version"} {
		code, out, diag := invoke(t, ctx, "help", name)
		if code != ok || !strings.Contains(out, "Usage") || diag != "" {
			t.Errorf("help %s: %d %q %q", name, code, out, diag)
		}
	}
	for _, args := range [][]string{{"unrecognized"}, {"test", "--timeout", "11m"}, {"test", "--suite", "portable", "--config", "example.yaml"},
		{"status", "--management", "localhost:8082", "--token-file", "unread.txt"}, {"-config", ""}} {
		code, out, diag := invoke(t, ctx, args...)
		if code != 2 || out != "" || diag == "" {
			t.Errorf("%v: %d %q %q", args, code, out, diag)
		}
	}
	code, out, _ := invoke(t, ctx, "version", "--json")
	if code != ok || !strings.Contains(out, `"go":"go`) || !strings.Contains(out, `"platform":`) {
		t.Fatalf("version %d %s", code, out)
	}
	dir := filepath.Join(t.TempDir(), "project space")
	code, _, diag := invoke(t, ctx, "init", "--dir", dir)
	if code != ok {
		t.Fatalf("init: %d %s", code, diag)
	}
	paths := []string{"--config", filepath.Join(dir, "stresswire.yaml"), "--suite-file", filepath.Join(dir, "suite.yaml"),
		"--targets", filepath.Join(dir, "targets.yaml")}
	code, _, diag = invoke(t, ctx, append([]string{"validate"}, paths...)...)
	if code != ok {
		t.Fatalf("validate: %d %s", code, diag)
	}
	configFile := filepath.Join(dir, "stresswire.yaml")
	if err := os.WriteFile(configFile, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, _ = invoke(t, ctx, "init", "--dir", dir)
	if code != invalidInput {
		t.Fatalf("existing files: %d", code)
	}
	if kept, _ := os.ReadFile(configFile); string(kept) != "existing" {
		t.Fatal("existing configuration changed")
	}
	rollback := t.TempDir()
	if err := os.WriteFile(filepath.Join(rollback, "targets.yaml"), []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, _ = invoke(t, ctx, "init", "--dir", rollback)
	if _, err := os.Stat(filepath.Join(rollback, "stresswire.yaml")); code != invalidInput || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial init: %d %v", code, err)
	}
}

type junitSuite struct {
	XMLName    xml.Name        `xml:"testsuite"`
	Name       string          `xml:"name,attr"`
	Tests      int             `xml:"tests,attr"`
	Failures   int             `xml:"failures,attr"`
	Errors     int             `xml:"errors,attr"`
	Properties []junitProperty `xml:"properties>property"`
	Cases      []struct{}      `xml:"testcase"`
}

type junitProperty struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type junitStepDiagnostics struct {
	Phase       string                             `json:"phase"`
	Correlated  int                                `json:"correlated"`
	Samples     int                                `json:"samples"`
	Capture     *proxy.ObservationGap              `json:"capture,omitempty"`
	Diagnostics []resilience.ObservationDiagnostic `json:"diagnostics"`
}

func TestCLIExitAndJUnit(t *testing.T) {
	closed, err := os.CreateTemp(t.TempDir(), "closed")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	// Pin public exit numbers independently of the internal constants.
	for _, test := range []struct {
		state       resilience.State
		cleanup     string
		code        exitCode
		fail, fault bool
	}{
		{resilience.Passed, "released", 0, false, false},
		{resilience.Failed, "released", 1, true, false},
		{resilience.Inconclusive, "released", 3, false, true},
		{resilience.ExecutionError, "released", 4, false, true},
		{resilience.Cancelled, "released", 130, false, true},
		{resilience.TimedOut, "released", 124, false, true},
		{resilience.Passed, "recovery_required", 5, false, true},
	} {
		t.Run(string(test.state)+test.cleanup, func(t *testing.T) {
			run := resilience.Run{ID: 1, Suite: "suite<&>", State: test.state, Cleanup: test.cleanup,
				Tests: []resilience.TestResult{{Definition: resilience.Test{ID: "sample"}, State: test.state,
					Steps: []resilience.StepResult{{Kind: "verify", Assertions: []resilience.AssertionResult{
						{Type: "recovered", State: test.state, Reason: "synthetic-secret should never be echoed"},
					}}}}}}
			if got := exitForRun(run); got != test.code {
				t.Fatalf("exit %d, want %d", got, test.code)
			}
			// A broken export supersedes the engine outcome, except when
			// cleanup was already unconfirmed.
			want := exitCode(4)
			if test.code == 5 {
				want = 5
			}
			code, err := withReports(closed, io.Discard, "-", "", func() (resilience.Run, []byte, error) {
				return run, nil, nil
			})
			var failure cliError
			if code != want || !errors.As(err, &failure) || failure.code != want {
				t.Fatalf("broken export exit %d, want %d: %v", code, want, err)
			}
			body, err := resilience.JUnit(run)
			if err != nil {
				t.Fatal(err)
			}
			var decoded junitSuite
			if err := xml.Unmarshal(body, &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.Name != run.Suite || decoded.Tests != len(decoded.Cases) ||
				(decoded.Failures > 0) != test.fail || (decoded.Errors > 0) != test.fault ||
				bytes.Contains(body, []byte("synthetic-secret")) {
				t.Fatalf("JUnit report: %s", body)
			}
			var jsonReport bytes.Buffer
			if err := exportRun(&jsonReport, "-", "json", run, nil); err != nil {
				t.Fatal(err)
			}
			var persisted resilience.Run
			if err := json.Unmarshal(jsonReport.Bytes(), &persisted, config.JSONOptions()); err != nil || persisted.State != run.State {
				t.Fatalf("JSON report: %v", err)
			}
		})
	}
	if err := exportRun(io.Discard, filepath.Join(t.TempDir(), "missing", "report.xml"), "junit", resilience.Run{}, nil); err == nil {
		t.Fatal("reported success despite an output path error")
	}
}

func TestCLIStandalone(t *testing.T) {
	tempState := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, tempState)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(proxy.ContextHeader) != "" {
			t.Error("test capability crossed into the dependency")
			w.WriteHeader(400)
			return
		}
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(200)
	}))
	defer upstream.Close()
	for _, outcome := range []string{"passed", "failed", "recovery-404", "recovery-404-with-mode", "absent-fault", "inconclusive", "application-only", "cancelled", "timeout", "occupied"} {
		t.Run(outcome, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			address := listener.Addr().String()
			if outcome != "occupied" {
				listener.Close()
			}
			atFault := make(chan struct{}, 1)
			var appCalls atomic.Int32
			app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				appCalls.Add(1)
				if outcome == "application-only" {
					w.WriteHeader(200)
					return
				}
				request, err := http.NewRequestWithContext(r.Context(), "GET", "http://"+address+"/bank"+r.URL.Path, nil)
				if err != nil {
					w.WriteHeader(500)
					return
				}
				if outcome != "inconclusive" {
					request.Header.Set(proxy.ContextHeader, r.Header.Get(proxy.ContextHeader))
				}
				response, err := http.DefaultClient.Do(request)
				if err != nil {
					w.WriteHeader(500)
					return
				}
				defer response.Body.Close()
				if r.URL.Path == "/missing" && response.StatusCode != http.StatusNotFound {
					t.Errorf("dependency returned %d, want 404", response.StatusCode)
				}
				w.Header().Set("X-Test-Mode", "live")
				if response.StatusCode != http.StatusOK {
					w.Header().Set("X-Test-Mode", "fallback")
				}
				if response.StatusCode == 503 {
					select {
					case atFault <- struct{}{}:
					default:
					}
				}
				w.WriteHeader(200)
			}))
			defer app.Close()
			dir := t.TempDir()
			write := func(name, value string) string {
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
					t.Fatal(err)
				}
				return path
			}
			proxyConfig := starterConfig
			if outcome == "application-only" {
				proxyConfig, _, _ = strings.Cut(proxyConfig, "scenarios:")
			}
			configFile := write("config.yaml", strings.NewReplacer("127.0.0.1:8080", address, "http://127.0.0.1:8092", upstream.URL).Replace(proxyConfig))
			targets := write("targets.yaml", strings.ReplaceAll(starterTargets, "http://127.0.0.1:8091", app.URL))
			definition, err := resilience.ParseSuite(strings.NewReader(starterSuite))
			if err != nil {
				t.Fatal(err)
			}
			test := &definition.Tests[0]
			test.Intent = resilience.IntentVerified
			missingDependency := outcome == "recovery-404" || outcome == "recovery-404-with-mode"
			step := &test.Steps[2]
			step.Assertions[1] = resilience.Assertion{Type: "status_equals", Status: 200}
			if missingDependency {
				// v1 recovered checks the application status and a fault-free
				// dependency response. Only the extra assertion detects fallback.
				verify := &test.Steps[4]
				verify.Path = "/missing"
				if outcome == "recovery-404-with-mode" {
					verify.Assertions = append(verify.Assertions, resilience.Assertion{
						Type: "header_equals", Header: "X-Test-Mode", Value: new("live"),
					})
				}
			}
			if outcome == "failed" {
				step.Assertions[1].Status = 503
			}
			if outcome == "absent-fault" {
				step.Assertions[0].Fault = string(faults.RateLimit)
			}
			if outcome == "application-only" {
				test.Intent, test.Scenario = resilience.IntentApplicationOnly, ""
				direct := test.Steps[0]
				direct.Kind = "request"
				test.Steps = []resilience.Step{direct}
			}
			if outcome == "cancelled" || outcome == "timeout" {
				steps := definition.Tests[0].Steps
				definition.Tests[0].Steps = append(append(steps[:4:4], resilience.Step{Kind: "wait", Wait: 3 * time.Second}), steps[4])
			}
			raw, err := yaml.Marshal(definition)
			if err != nil {
				t.Fatal(err)
			}
			suite := write("suite.yaml", string(raw))
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			args := []string{"test", "--config", configFile, "--targets", targets, "--suite-file", suite}
			if outcome == "passed" {
				existing := write("existing.xml", "keep me")
				fresh := filepath.Join(dir, "fresh.json")
				for _, path := range []string{existing, filepath.Join(dir, "missing", "report.xml")} {
					code, _, diag := invoke(t, ctx, append(args, "--json", fresh, "--junit", path)...)
					if code != executionError || appCalls.Load() != 0 || !strings.Contains(diag, "reserve report") {
						t.Fatalf("invalid report destination: code=%d application calls=%d %s", code, appCalls.Load(), diag)
					}
					if _, err := os.Stat(fresh); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("partial reservation still exists: %v", err)
					}
				}
				if kept, err := os.ReadFile(existing); err != nil || string(kept) != "keep me" {
					t.Fatal("existing report changed")
				}
			}
			if outcome == "timeout" {
				args = append(args, "--timeout", "1s")
			}
			var code exitCode
			var body, diag string
			if outcome == "cancelled" && runtime.GOOS != "windows" {
				executable, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				child := exec.CommandContext(ctx, executable, append([]string{"-test.run=^TestCLIProcess$", "--"}, args...)...)
				child.Env = append(os.Environ(), "STRESSWIRE_CLI_PROCESS=1", "GORACE=atexit_sleep_ms=0")
				var stdout, stderr bytes.Buffer
				child.Stdout, child.Stderr = &stdout, &stderr
				if err := child.Start(); err != nil {
					t.Fatal(err)
				}
				select {
				case <-atFault:
					if err := child.Process.Signal(os.Interrupt); err != nil {
						stop()
						_ = child.Wait()
						t.Fatal(err)
					}
				case <-time.After(5 * time.Second):
					stop()
					_ = child.Wait()
					t.Fatal("child did not start its synthetic fault phase")
				}
				var exited *exec.ExitError
				if err := child.Wait(); errors.As(err, &exited) {
					code = exitCode(exited.ExitCode())
				} else if err != nil {
					t.Fatal(err)
				}
				body, diag = stdout.String(), stderr.String()
			} else {
				if outcome == "cancelled" {
					go func() {
						select {
						case <-atFault:
							stop()
						case <-ctx.Done():
						}
					}()
				}
				code, body, diag = invoke(t, ctx, args...)
			}
			want := map[string]exitCode{"passed": ok, "failed": assertionFailed, "absent-fault": assertionFailed,
				"recovery-404": ok, "recovery-404-with-mode": assertionFailed,
				"inconclusive": inconclusive, "application-only": ok,
				"cancelled": cancelled, "timeout": timedOut, "occupied": executionError}[outcome]
			if code != want {
				t.Fatalf("exit %d instead of %d: %s\n%s", code, want, body, diag)
			}
			if outcome == "occupied" {
				if body != "" || !strings.Contains(diag, "port is free") {
					t.Fatalf("startup failure: %s %s", body, diag)
				}
				return
			}
			var run resilience.Run
			if err := json.Unmarshal([]byte(body), &run, config.JSONOptions()); err != nil || run.Cleanup != "released" {
				t.Fatalf("cleanup and report: %v %s", err, body)
			}
			result := run.Tests[0]
			if result.Intent != test.Intent {
				t.Fatalf("recorded intent = %q, want %q", result.Intent, test.Intent)
			}
			if outcome == "application-only" && (result.ScenarioService != "" || result.State != resilience.Passed ||
				len(result.Steps) != 1 || result.Steps[0].Evidence.Correlated != 0) {
				t.Fatalf("application-only test required dependency evidence: %+v", result)
			}
			if missingDependency {
				verify := result.Steps[4]
				if verify.Evidence.Status != 200 || verify.Assertions[0].State != resilience.Passed ||
					len(verify.Evidence.Observations) != 1 || !verify.Evidence.Observations[0].Forwarded ||
					verify.Evidence.Observations[0].UpstreamError {
					t.Fatalf("unexpected recovery evidence: %+v", verify)
				}
				if outcome == "recovery-404-with-mode" && verify.Assertions[1].State != resilience.Failed {
					t.Fatal("live mode assertion did not detect the fallback")
				}
			}
			if outcome == "absent-fault" && result.Steps[2].Assertions[0].Reason != "expected_fault_not_observed" {
				t.Fatalf("absent fault was not conclusive: %+v", result.Steps[2].Assertions[0])
			}
			if rebound, err := net.Listen("tcp", address); err != nil {
				t.Fatalf("standalone listener was not reclaimed: %v", err)
			} else {
				rebound.Close()
			}
		})
	}
	entries, err := os.ReadDir(tempState)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary state retained: %v %v", entries, err)
	}
}

func TestCLIManagementCredentialBoundaries(t *testing.T) {
	ctx := t.Context()
	token := strings.Repeat("a", 64)
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := management.ReadToken(file + ".missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing token: %v", err)
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("client followed redirect")
	}))
	defer other.Close()
	codeForUI := strings.Repeat("b", 42) + "c"
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("operator credential missing")
		}
		switch r.URL.Path {
		case "/api/v1/status":
			_, _ = io.WriteString(w, `{"data":{"mode":"managed","revision":1,"uptime_seconds":4,"process_id":"0123456789abcdef0123456789abcdef"}}`)
		case "/api/v1/browser/bootstrap":
			_, _ = io.WriteString(w, `{"data":{"code":"`+codeForUI+`","expires_at":"`+time.Now().Add(time.Minute).UTC().Format(time.RFC3339)+`"}}`)
		default:
			http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
		}
	})
	server := httptest.NewServer(handler)
	defer server.Close()
	common := []string{"--management", strings.TrimPrefix(server.URL, "http://"), "--token-file", file}
	code, out, diag := invoke(t, ctx, append([]string{"status", "--json"}, common...)...)
	if code != ok || !strings.Contains(out, "0123456789abcdef") || strings.Contains(out+diag, token) {
		t.Fatalf("status: %d %s", code, diag)
	}
	code, out, diag = invoke(t, ctx, append([]string{"ui", "--no-open"}, common...)...)
	if code != ok || !strings.Contains(out, codeForUI) || !strings.Contains(out, server.URL+"/app/\n") || strings.Contains(out+diag, token) {
		t.Fatalf("bootstrap: %d %s", code, diag)
	}
	code, out, diag = invoke(t, ctx, append([]string{"report", "--run", "1"}, common...)...)
	if code == ok || out != "" || strings.Contains(diag, token) {
		t.Fatalf("redirect: %d %s", code, diag)
	}
}

func TestCLIManagedAdmissionIsNeverRetried(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(strings.Repeat("a", 64)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		status int
		reply  string
		exit   exitCode
	}{
		{"stale suite", 412, `{}`, 4},
		{"lost run ID", 202, `{"data":{}}`, 4},
		{"process replaced after admission", 202, `{"data":{"id":1}}`, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var admissions atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/status":
					// The replacement might reuse the old run ID. It must not receive a cancellation.
					fmt.Fprintf(w, `{"data":{"mode":"managed","revision":1,"process_id":"%032x"}}`, admissions.Load()+1)
				case "GET /api/v1/test-suites/example":
					w.Header().Set("ETag", `"suite-7"`)
					io.WriteString(w, `{"data":{"revision":7,"suite":{"id":"example"}}}`)
				case "POST /api/v1/test-suites/example/run":
					if r.Header.Get("If-Match") != `"suite-7"` {
						t.Error("admission lost the suite precondition")
					}
					admissions.Add(1)
					w.WriteHeader(tc.status)
					io.WriteString(w, tc.reply)
				default:
					t.Error("unexpected request after admission")
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			code, out, diag := invoke(t, t.Context(), "test", "--management",
				strings.TrimPrefix(server.URL, "http://"), "--token-file", file, "--suite", "example")
			if code != tc.exit || admissions.Load() != 1 || out != "" || diag == "" {
				t.Fatalf("exit=%d admissions=%d stdout=%q diagnostics=%q", code, admissions.Load(), out, diag)
			}
		})
	}
}

func TestCLIProcess(t *testing.T) {
	if os.Getenv("STRESSWIRE_CLI_PROCESS") != "1" {
		return
	}
	for index, argument := range os.Args {
		if argument == "--" {
			os.Args = append(os.Args[:1], os.Args[index+1:]...)
			main()
			return
		}
	}
	t.Fatal("missing subprocess command")
}

func TestCLIManagedRunAndRetainedReport(t *testing.T) {
	const requestsPerBulkStep = 9
	bulkService := strings.Repeat("b", 63)
	proxyAddr, managedAddr := freeAddress(t), freeAddress(t)
	for proxyAddr == managedAddr {
		managedAddr = freeAddress(t)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(proxy.ContextHeader) != "" {
			t.Error("scoped token leaked to dependency")
			w.WriteHeader(400)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/request/") || r.URL.Path == "/unavailable" {
			w.WriteHeader(502)
			return
		}
		w.WriteHeader(200)
	}))
	defer upstream.Close()
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app-only" {
			w.WriteHeader(200)
			return
		}
		path, attempts := "/bank/balance", 1
		if strings.HasPrefix(r.URL.Path, "/bulk/") {
			path, attempts = r.URL.Path, requestsPerBulkStep
		}
		if strings.HasPrefix(path, "/bulk/verify/") {
			attempts--
		}
		for i := range attempts {
			requestPath := path
			if i < 3 && strings.HasPrefix(path, "/bulk/verify/") {
				requestPath = "/bulk/unavailable"
			}
			request, err := http.NewRequestWithContext(r.Context(), "GET", "http://"+proxyAddr+requestPath, nil)
			if err != nil {
				w.WriteHeader(500)
				return
			}
			request.Header.Set(proxy.ContextHeader, r.Header.Get(proxy.ContextHeader))
			reply, err := http.DefaultClient.Do(request)
			if err != nil {
				w.WriteHeader(500)
				return
			}
			io.Copy(io.Discard, reply.Body)
			reply.Body.Close()
			if reply.StatusCode == 503 {
				w.Header().Set("X-Test-Mode", "fallback")
			}
		}
		w.WriteHeader(200)
	}))
	defer app.Close()
	dir := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	tokenPath, targets := filepath.Join(dir, "token"), filepath.Join(dir, "targets.yaml")
	if err := os.WriteFile(targets, []byte(strings.ReplaceAll(starterTargets, "http://127.0.0.1:8091", app.URL)), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := config.ParseDocument(strings.NewReader(strings.NewReplacer(
		"127.0.0.1:8080", proxyAddr, "http://127.0.0.1:8092", upstream.URL).Replace(starterConfig)))
	if err != nil {
		t.Fatal(err)
	}
	doc.Services = append(doc.Services, config.ServiceDefinition{Name: bulkService, Route: "/bulk", Upstream: upstream.URL})
	doc.Scenarios = append(doc.Scenarios, config.ScenarioDefinition{
		Name: "bulk-latency", Service: bulkService,
		Rules: []config.RuleDefinition{{Fault: faults.Definition{Type: faults.Latency, Duration: new(time.Nanosecond)}}},
	})
	settings, err := doc.Compile(true)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- serveManaged(ctx, managedOptions{database: filepath.Join(dir, "state.db"),
			listen: managedAddr, tokenFile: tokenPath, testTargets: targets}, doc, settings.Server, slog.New(slog.DiscardHandler))
	}()
	t.Cleanup(func() {
		stop()
		select {
		case err := <-serverErr:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("managed instance did not stop")
		}
	})
	opts := connectionFlags{address: managedAddr, tokenPath: tokenPath}
	var client *apiClient
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		client, err = opts.connect()
		if err != nil {
			continue
		}
		if _, _, err = client.status(ctx); err == nil {
			break
		}
		client.http.CloseIdleConnections()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer client.http.CloseIdleConnections()
	suite, err := resilience.ParseSuite(strings.NewReader(starterSuite))
	if err != nil {
		t.Fatal(err)
	}
	slow := suite.Tests[0]
	slow.ID = "interrupted"
	slow.Steps = append(append(slow.Steps[:4:4], resilience.Step{Kind: "wait", Wait: 3 * time.Second}), slow.Steps[4])
	suite.Tests = append(suite.Tests, slow)
	importSuite := func(suite resilience.Suite) {
		t.Helper()
		if err := suite.Validate(); err != nil {
			t.Fatal(err)
		}
		suiteYAML, err := yaml.Marshal(suite)
		if err != nil {
			t.Fatal(err)
		}
		importRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, client.base+"/api/v1/test-definitions/import", bytes.NewReader(suiteYAML))
		if err != nil {
			t.Fatal(err)
		}
		importRequest.Header.Set("Authorization", "Bearer "+client.token)
		importRequest.Header.Set("Content-Type", "application/yaml")
		created, err := client.http.Do(importRequest)
		if err != nil {
			t.Fatal(err)
		}
		created.Body.Close()
		if created.StatusCode != 201 {
			t.Fatalf("import status %d", created.StatusCode)
		}
	}
	importSuite(suite)
	flags := []string{"--management", managedAddr, "--token-file", tokenPath}
	code, body, diag := invoke(t, ctx, append([]string{"test", "--suite", "account-resilience", "--case", "fallback-and-recovery"}, flags...)...)
	if code != ok || strings.Contains(body+diag, client.token) {
		t.Fatalf("managed run: %d %s %s", code, body, diag)
	}
	code, report, diag := invoke(t, ctx, append([]string{"report", "--run", "1"}, flags...)...)
	if code != ok || report != body {
		t.Fatalf("retained JSON export differs: %d %s", code, diag)
	}
	code, report, diag = invoke(t, ctx, append([]string{"report", "--run", "1", "--format", "junit"}, flags...)...)
	var parsed junitSuite
	if code != ok || strings.Contains(report+diag, client.token) || xml.Unmarshal([]byte(report), &parsed) != nil ||
		parsed.Failures != 0 || parsed.Errors != 0 || parsed.Tests < 1 {
		t.Fatalf("retained JUnit: %d %s %s", code, report, diag)
	}
	code, report, diag = invoke(t, ctx, append([]string{"test", "--suite", "account-resilience", "--case", "interrupted", "--timeout", "500ms"}, flags...)...)
	var interrupted resilience.Run
	if code != timedOut || json.Unmarshal([]byte(report), &interrupted, config.JSONOptions()) != nil ||
		interrupted.Cleanup != "released" || interrupted.State != resilience.Cancelled ||
		interrupted.DefinitionRevision != 1 {
		t.Fatalf("managed cancellation: %d %s %s", code, report, diag)
	}
	response, err := http.Get("http://" + proxyAddr + "/bank/balance")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatalf("isolated execution changed live scenario: %d", response.StatusCode)
	}

	bulk := resilience.Suite{Version: resilience.Version, ID: "report-budget"}
	for i := range resilience.MaxTests {
		test := resilience.Test{
			ID: "case-" + strconv.Itoa(i), Target: "account-application", Scenario: "bulk-latency",
			Intent: resilience.IntentVerified, Timeout: 15 * time.Second,
		}
		for index := range resilience.MaxSteps {
			kind := "request"
			switch index {
			case 0:
				kind = "baseline"
			case 1:
				test.Steps = append(test.Steps, resilience.Step{Kind: "activate"})
				continue
			case resilience.MaxSteps - 2:
				test.Steps = append(test.Steps, resilience.Step{Kind: "deactivate"})
				continue
			case resilience.MaxSteps - 1:
				kind = "verify"
			}
			condition := resilience.Assertion{Type: "status_equals", Status: 200}
			switch index {
			case 2:
				condition = resilience.Assertion{Type: "fault_injected", Service: bulkService, Fault: string(faults.Latency)}
			case resilience.MaxSteps - 1:
				condition = resilience.Assertion{Type: "recovered", Statuses: []int{200}}
			}
			test.Steps = append(test.Steps, resilience.Step{
				Kind: kind, Method: "GET", Path: "/bulk/" + kind + "/" + strings.Repeat("x", 12), Timeout: 5 * time.Second,
				Assertions: []resilience.Assertion{condition, {Type: "duration_below", Threshold: 5 * time.Second}},
			})
		}
		bulk.Tests = append(bulk.Tests, test)
	}
	importSuite(bulk)
	junitPath := filepath.Join(dir, "budget.xml")
	code, report, diag = invoke(t, ctx, append([]string{"test", "--suite", bulk.ID, "--junit", junitPath}, flags...)...)
	if code != ok {
		t.Fatalf("large managed run: exit %d: %s", code, diag)
	}
	var large resilience.Run
	if err := json.Unmarshal([]byte(report), &large, config.JSONOptions()); err != nil {
		t.Fatal(err)
	}
	if large.State != resilience.Passed || large.Cleanup != "released" || len(large.Tests) != resilience.MaxTests ||
		len(report) > resilience.MaxReportBytes+1 {
		t.Fatalf("large run state=%s cleanup=%s cases=%d bytes=%d", large.State, large.Cleanup, len(large.Tests), len(report))
	}
	for _, test := range large.Tests {
		if len(test.Steps) != resilience.MaxSteps || test.Intent != resilience.IntentVerified || test.State != resilience.Passed {
			t.Fatalf("%s recorded %d steps with %s intent and %s state", test.Definition.ID, len(test.Steps), test.Intent, test.State)
		}
		for _, step := range test.Steps {
			evidence := step.Evidence
			if evidence == nil {
				continue
			}
			want := requestsPerBulkStep
			if step.Kind == "verify" {
				want--
				if len(evidence.Observations) >= want || !slices.Contains(evidence.Limitations, resilience.ReportSamplesTruncated) ||
					evidence.Capture != nil || !slices.ContainsFunc(evidence.Diagnostics, func(item resilience.ObservationDiagnostic) bool {
					return item.Code == resilience.ReportSamplesTruncated
				}) {
					t.Fatalf("%s verify evidence did not disclose sample reduction: %+v", test.Definition.ID, evidence)
				}
				if !slices.ContainsFunc(evidence.Observations, func(sample resilience.ProxyEvidence) bool {
					return sample.Service == bulkService && sample.UpstreamResponded && !sample.UpstreamError
				}) {
					t.Fatalf("%s lost its restored upstream sample", test.Definition.ID)
				}
			}
			if step.Kind == "request" && !slices.ContainsFunc(evidence.Observations, func(sample resilience.ProxyEvidence) bool {
				return sample.Fault == faults.Latency && sample.UpstreamError
			}) {
				t.Fatalf("%s step %d lost its latency and genuine upstream failure sample", test.Definition.ID, step.Index)
			}
			if evidence.Correlated != want {
				t.Fatalf("%s step %d observed %d requests, want %d", test.Definition.ID, step.Index, evidence.Correlated, want)
			}
		}
	}
	xmlReport, err := os.ReadFile(junitPath)
	if err != nil {
		t.Fatal(err)
	}
	var bulkJUnit junitSuite
	if err := xml.Unmarshal(xmlReport, &bulkJUnit); err != nil || bulkJUnit.Tests != resilience.MaxTests*(2*(resilience.MaxSteps-2)+1) ||
		bulkJUnit.Failures != 0 || bulkJUnit.Errors != 0 ||
		!slices.Contains(bulkJUnit.Properties, junitProperty{resilience.ReportSamplesTruncated, "true"}) {
		t.Fatalf("large JUnit report: cases=%d failures=%d errors=%d: %v", bulkJUnit.Tests, bulkJUnit.Failures, bulkJUnit.Errors, err)
	}
	compacted := large.Tests[0].Steps[resilience.MaxSteps-1]
	name := fmt.Sprintf("case.%s.step.%d.diagnostics", large.Tests[0].Definition.ID, compacted.Index+1)
	property := slices.IndexFunc(bulkJUnit.Properties, func(item junitProperty) bool { return item.Name == name })
	var compactedProjection junitStepDiagnostics
	if property < 0 || json.Unmarshal([]byte(bulkJUnit.Properties[property].Value), &compactedProjection, config.JSONOptions()) != nil ||
		compactedProjection.Capture != nil || compactedProjection.Correlated != compacted.Evidence.Correlated ||
		compactedProjection.Samples != len(compacted.Evidence.Observations) ||
		!reflect.DeepEqual(compactedProjection.Diagnostics, compacted.Evidence.Diagnostics) {
		t.Fatalf("compacted JUnit evidence differs from persisted JSON: %+v", compactedProjection)
	}
	code, retained, diag := invoke(t, ctx, append([]string{"report", "--run", strconv.FormatUint(large.ID, 10)}, flags...)...)
	if code != ok || retained != report {
		t.Fatalf("retained large JSON report differs: exit %d: %s", code, diag)
	}
	code, _, diag = invoke(t, ctx, append([]string{"test", "--suite", suite.ID, "--case", suite.Tests[0].ID}, flags...)...)
	if code != ok {
		t.Fatalf("next run after large report: exit %d: %s", code, diag)
	}

	legacy := suite.Tests[0]
	verified := legacy
	verified.ID, verified.Intent = "verified", resilience.IntentVerified
	application := legacy
	application.ID, application.Intent, application.Scenario = "application", resilience.IntentApplicationOnly, ""
	direct := application.Steps[0]
	direct.Kind, direct.Path = "request", "/app-only"
	application.Steps = []resilience.Step{direct}
	mixed := resilience.Suite{Version: resilience.Version, ID: "mixed", Tests: []resilience.Test{verified, application, legacy}}
	importSuite(mixed)
	mixedXML := filepath.Join(dir, "mixed.xml")
	code, report, diag = invoke(t, ctx, append([]string{"test", "--suite", mixed.ID, "--junit", mixedXML}, flags...)...)
	if code != ok {
		t.Fatalf("mixed managed run: exit %d: %s", code, diag)
	}
	var finished resilience.Run
	if err := json.Unmarshal([]byte(report), &finished, config.JSONOptions()); err != nil {
		t.Fatal(err)
	}
	managedRun, original, err := client.report(ctx, finished.ID)
	if err != nil || strings.TrimSpace(string(original)) != strings.TrimSpace(report) ||
		finished.State != resilience.Passed || managedRun.State != finished.State || len(finished.Tests) != len(mixed.Tests) {
		t.Fatalf("mixed management and CLI outcomes differ: %+v %v", managedRun, err)
	}
	xmlReport, err = os.ReadFile(mixedXML)
	if err != nil {
		t.Fatal(err)
	}
	var mixedJUnit junitSuite
	if err := xml.Unmarshal(xmlReport, &mixedJUnit); err != nil || mixedJUnit.Failures != 0 || mixedJUnit.Errors != 0 {
		t.Fatalf("mixed JUnit outcome: %+v %v", mixedJUnit, err)
	}
	for i, intent := range []resilience.CaseIntent{resilience.IntentVerified, resilience.IntentApplicationOnly, resilience.IntentLegacy} {
		result := finished.Tests[i]
		prefix := "case." + result.Definition.ID
		if result.Intent != intent || result.State != resilience.Passed ||
			!slices.Contains(mixedJUnit.Properties, junitProperty{prefix + ".intent", string(intent)}) ||
			!slices.Contains(mixedJUnit.Properties, junitProperty{prefix + ".outcome", string(result.State)}) {
			t.Fatalf("mixed case %s classified inconsistently: %+v", result.Definition.ID, result)
		}
		if intent == resilience.IntentApplicationOnly && (result.Steps[0].Evidence.Correlated != 0 || len(result.Steps[0].Evidence.Diagnostics) != 0) {
			t.Fatalf("application-only control unexpectedly gained dependency evidence or diagnostics: %+v", result)
		}
	}

	unattributed := verified
	unattributed.ID = "unattributed"
	unattributed.Steps = slices.Clone(verified.Steps)
	unattributed.Steps[2].Path = "/app-only"
	unattributed.Steps[2].Assertions = []resilience.Assertion{
		{Type: "fault_injected", Service: "bank", Fault: string(faults.HTTPError)},
		{Type: "status_equals", Status: 200},
	}
	diagnosticSuite := resilience.Suite{Version: resilience.Version, ID: "diagnostic", Tests: []resilience.Test{unattributed}}
	importSuite(diagnosticSuite)
	diagnosticXML := filepath.Join(dir, "diagnostic.xml")
	code, report, diag = invoke(t, ctx, append([]string{"test", "--suite", diagnosticSuite.ID, "--junit", diagnosticXML}, flags...)...)
	if code != inconclusive || !strings.Contains(diag, "unattributed · request 3 · 0 captured") ||
		!strings.Contains(diag, "expected service bank (0 captured)") {
		t.Fatalf("CLI diagnostics did not explain the missing attribution: %d %s", code, diag)
	}
	var missing resilience.Run
	if err := json.Unmarshal([]byte(report), &missing, config.JSONOptions()); err != nil {
		t.Fatal(err)
	}
	step := missing.Tests[0].Steps[2]
	evidence := step.Evidence
	if missing.State != resilience.Inconclusive || evidence == nil || evidence.Correlated != 0 || len(evidence.Diagnostics) != 1 ||
		evidence.Diagnostics[0].Code != resilience.DiagnosticMissingAttribution || evidence.Diagnostics[0].ExpectedService != "bank" {
		t.Fatalf("missing JSON diagnostics: %+v", step)
	}
	var managementDetail struct {
		Data resilience.Run `json:"data"`
	}
	raw, _, err := client.request(ctx, http.MethodGet, runAPIPath(missing.ID), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &managementDetail, config.JSONOptions()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(managementDetail.Data, missing) {
		t.Fatalf("management API run detail differs from CLI JSON: management=%+v CLI=%+v", managementDetail.Data, missing)
	}
	xmlReport, err = os.ReadFile(diagnosticXML)
	if err != nil {
		t.Fatal(err)
	}
	var diagnosticJUnit junitSuite
	if err := xml.Unmarshal(xmlReport, &diagnosticJUnit); err != nil || diagnosticJUnit.Failures != 0 || diagnosticJUnit.Errors == 0 {
		t.Fatalf("JUnit diagnostics changed the inconclusive outcome: %+v %v", diagnosticJUnit, err)
	}
	var projection junitStepDiagnostics
	var guidance string
	for _, property := range diagnosticJUnit.Properties {
		switch property.Name {
		case "case.unattributed.step.3.diagnostics":
			if err := json.Unmarshal([]byte(property.Value), &projection, config.JSONOptions()); err != nil {
				t.Fatal(err)
			}
		case "diagnostic_guidance." + resilience.DiagnosticMissingAttribution:
			guidance = property.Value
		}
	}
	if projection.Phase != step.Kind || projection.Correlated != evidence.Correlated ||
		projection.Samples != len(evidence.Observations) || !reflect.DeepEqual(projection.Diagnostics, evidence.Diagnostics) ||
		guidance == "" || !strings.Contains(diag, guidance) ||
		strings.Contains(report+diag+string(xmlReport), client.token) {
		t.Fatalf("JUnit, CLI and persisted diagnostics differ or contain credentials: %+v", projection)
	}
}
