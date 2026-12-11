package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/management"
	"github.com/stresswire/stresswire/internal/proxy"
	"github.com/stresswire/stresswire/internal/resilience"
	"go.yaml.in/yaml/v3"
)

func invoke(t *testing.T, ctx context.Context, args ...string) (exitCode, string, string) {
	t.Helper()
	var out, diagnostics bytes.Buffer
	result := cli(ctx, args, &out, &diagnostics)
	return result, out.String(), diagnostics.String()
}

func TestCLIHelpValidationAndInitialization(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"init", "start", "status", "ui", "validate", "test", "report", "version"} {
		code, out, diag := invoke(t, ctx, "help", name)
		if code != ok || !strings.Contains(out, "Usage") || diag != "" {
			t.Errorf("help %s: %d %q %q", name, code, out, diag)
		}
	}
	for _, args := range [][]string{{"unrecognized"}, {"test", "--timeout", "11m"}, {"test", "--suite", "portable", "--config", "example.yaml"},
		{"status", "--management", "localhost:8082", "--token-file", "unread.txt"}, {"-config", ""}} {
		code, out, diag := invoke(t, ctx, args...)
		if code != invalidInput || out != "" || diag == "" {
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

func TestCLIExitAndJUnit(t *testing.T) {
	for _, test := range []struct {
		state       resilience.State
		cleanup     string
		code        exitCode
		fail, fault bool
	}{
		{resilience.Passed, "released", ok, false, false},
		{resilience.Failed, "released", assertionFailed, true, false},
		{resilience.Inconclusive, "released", inconclusive, false, true},
		{resilience.ExecutionError, "released", executionError, false, true},
		{resilience.Cancelled, "released", cancelled, false, true},
		{resilience.TimedOut, "released", timedOut, false, true},
		{resilience.Passed, "recovery_required", cleanupError, false, true},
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
			body, err := junit(run)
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
		w.WriteHeader(200)
	}))
	defer upstream.Close()
	for _, outcome := range []string{"passed", "failed", "inconclusive", "cancelled", "timeout", "occupied"} {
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
			app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				request, err := http.NewRequestWithContext(r.Context(), "GET", "http://"+address+"/bank/balance", nil)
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
				if response.StatusCode == 503 {
					w.Header().Set("X-Test-Mode", "fallback")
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
			configFile := write("config.yaml", strings.NewReplacer("127.0.0.1:8080", address, "http://127.0.0.1:8092", upstream.URL).Replace(starterConfig))
			targets := write("targets.yaml", strings.ReplaceAll(starterTargets, "http://127.0.0.1:8091", app.URL))
			definition, err := resilience.ParseSuite(strings.NewReader(starterSuite))
			if err != nil {
				t.Fatal(err)
			}
			step := &definition.Tests[0].Steps[2]
			step.Assertions = step.Assertions[:1]
			if outcome == "failed" {
				step.Assertions = append(step.Assertions, resilience.Assertion{Type: "status_equals", Status: 503})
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
			want := map[string]exitCode{"passed": ok, "failed": assertionFailed, "inconclusive": inconclusive,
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
		w.WriteHeader(200)
	}))
	defer upstream.Close()
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, err := http.NewRequestWithContext(r.Context(), "GET", "http://"+proxyAddr+"/bank/balance", nil)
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
		defer reply.Body.Close()
		if reply.StatusCode == 503 {
			w.Header().Set("X-Test-Mode", "fallback")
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
}
