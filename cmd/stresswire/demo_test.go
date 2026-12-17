package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/resilience"
)

func TestDemo(t *testing.T) {
	for _, tc := range []struct {
		id   string
		code exitCode
		text string
	}{
		{"outage", ok, "Verified resilience passed"}, {"missing-context", inconclusive, "cannot prove"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			xml := filepath.Join(dir, "results.xml")
			args := []string{"demo", "--json", "-", "--junit", xml}
			if tc.id != "outage" {
				args = append(args, "--case", tc.id)
			}
			code, out, diag := invoke(t, t.Context(), args...)
			if code != tc.code || !strings.Contains(diag, tc.text) {
				t.Fatalf("%d: %s", code, diag)
			}
			var run resilience.Run
			if err := json.Unmarshal([]byte(out), &run, config.JSONOptions()); err != nil {
				t.Fatal(err)
			}
			if run.Cleanup != "released" || len(run.Tests) != 1 || run.Tests[0].Definition.ID != tc.id || run.Tests[0].Intent != "verified" || len(run.Tests[0].Steps) != 5 {
				t.Fatal(out)
			}
			steps := run.Tests[0].Steps
			for _, i := range []int{0, 4} {
				e := steps[i].Evidence
				if e.Status != 200 || e.Correlated != 1 || !e.Observations[0].UpstreamResponded || !e.Observations[0].Forwarded {
					t.Fatal(out)
				}
			}
			active := steps[2].Evidence
			if active.Status != 200 {
				t.Fatal(out)
			}
			if tc.id == "outage" {
				if active.Correlated != 1 || active.Observations[0].Fault != "http_error" || active.Observations[0].Forwarded || steps[4].State != resilience.Passed {
					t.Fatal(out)
				}
			} else if active.Correlated != 0 || steps[4].State != resilience.Inconclusive || !strings.Contains(diag, "no_correlated_service_requests") || strings.Contains(diag, "Verified resilience passed") {
				t.Fatal(diag)
			}
			body, err := os.ReadFile(xml)
			if err != nil || !strings.Contains(string(body), tc.id) {
				t.Fatalf("JUnit: %v", err)
			}
			for _, text := range []string{string(body), out, diag} {
				if strings.Contains(text, "X-Stresswire-Test-Context") || strings.Contains(text, "One-time code") {
					t.Fatal("credential leaked")
				}
			}
		})
	}
}

func TestDemoInvalidAndReserved(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "new.json")
	existing := filepath.Join(dir, "protected")
	if err := os.WriteFile(existing, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--case", "deadline"}, {"--json", "-", "--junit", "-"}, {"--management", "127.0.0.1:8082"}, {"--json", first, "--junit", existing}} {
		code, out, diag := invoke(t, t.Context(), append([]string{"demo"}, args...)...)
		if (code != invalidInput && code != executionError) || strings.Contains(out, "Local bank demo") || strings.Contains(diag, "Local bank demo") {
			t.Fatalf("%d %s", code, diag)
		}
	}
	if _, err := os.Stat(first); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("leaked reservation")
	}
	if b, err := os.ReadFile(existing); err != nil || string(b) != "existing" {
		t.Fatal("modified user file")
	}
}

func TestDemoListenerLifecycle(t *testing.T) {
	for _, failAt := range []int{1, 2, 3, 4, 0} {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) {
			var addrs []string
			listen := func(ctx context.Context, network, addr string) (net.Listener, error) {
				if len(addrs)+1 == failAt {
					return nil, errors.New("synthetic bind failure")
				}
				if addr != "127.0.0.1:0" {
					t.Fatal(addr)
				}
				l, err := (&net.ListenConfig{}).Listen(ctx, network, addr)
				if err == nil {
					addrs = append(addrs, l.Addr().String())
				}
				return l, err
			}
			_, err := (demoOptions{id: "outage", console: failAt == 4, out: io.Discard, diag: io.Discard}).run(t.Context(), listen)
			if (err == nil) != (failAt == 0) || len(addrs) > 3 || (failAt == 0 && len(addrs) != 3) {
				t.Fatalf("listeners %v error %v", addrs, err)
			}
			for _, addr := range addrs {
				l, err := net.Listen("tcp4", addr)
				if err != nil {
					t.Fatalf("cannot reclaim %s: %v", addr, err)
				}
				l.Close()
			}
		})
	}
}

func TestDemoCancellation(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(key, dir)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Millisecond)
	defer cancel()
	code, _, diag := invoke(t, ctx, "demo")
	if code != timedOut || strings.Contains(diag, "Verified resilience passed") {
		t.Fatalf("%d %s", code, diag)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if code, _, _ := invoke(t, ctx, "demo"); code != cancelled {
		t.Fatal(code)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("temp files %v, %v", files, err)
	}
}

func TestDemoConsoleExpiry(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(key, dir)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	code, out, diag := invoke(t, ctx, "demo", "--console", "--case", "missing-context", "--json", "-")
	if code != inconclusive || !strings.Contains(diag, "Open Run history") || strings.Contains(out+diag, "One-time code") || !strings.Contains(out, "no_correlated_service_requests") {
		t.Fatalf("code %d: %s", code, diag)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("residual files %v, %v", files, err)
	}
}

func TestDemoTempFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	for _, key := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(key, missing)
	}
	for _, args := range [][]string{{"demo"}, {"demo", "--console"}} {
		code, _, diag := invoke(t, t.Context(), args...)
		if code != executionError || strings.Contains(diag, "Verified resilience passed") {
			t.Fatalf("%d: %s", code, diag)
		}
	}
}

func TestDemoBrokenExport(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	defer w.Close()
	if code := cli(t.Context(), []string{"demo", "--junit", "-"}, w, io.Discard); code != executionError {
		t.Fatalf("broken export code %d", code)
	}
}
