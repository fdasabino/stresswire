package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/fdasabino/stresswire/examples/resilience/recipes"
	"github.com/fdasabino/stresswire/internal/banking"
	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/httpserver"
	"github.com/fdasabino/stresswire/internal/resilience"
)

func demoCommand(parent context.Context, flags *flag.FlagSet, args []string, out, diag io.Writer) (exitCode, error) {
	console := flags.Bool("console", false, "keep a private authenticated console open for up to 10 minutes")
	id := flags.String("case", "outage", "outage or missing-context (intentionally inconclusive, exit 3)")
	jsonPath := flags.String("json", "", "new JSON report file or - for stdout")
	xmlPath := flags.String("junit", "", "new JUnit report file or - for stdout")
	if parsed, err := parseFlags(flags, args); !parsed {
		return ok, err
	}
	if *id != "outage" && *id != "missing-context" {
		return invalidInput, invalid(errors.New("--case must be outage or missing-context"))
	}
	opts := demoOptions{id: *id, console: *console, jsonPath: *jsonPath, xmlPath: *xmlPath, out: out, diag: diag}
	ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
	defer cancel()
	return opts.run(ctx, (&net.ListenConfig{}).Listen)
}

type demoOptions struct {
	id, jsonPath, xmlPath string
	console               bool
	out, diag             io.Writer
}

type listenFunc func(context.Context, string, string) (net.Listener, error)

func (d demoOptions) run(ctx context.Context, listen listenFunc) (code exitCode, result error) {
	started := time.Now()
	// Keep all listeners reserved until the owning servers have drained.
	var app, bank, proxy net.Listener
	for _, slot := range []*net.Listener{&app, &bank, &proxy} {
		l, err := listen(ctx, "tcp4", "127.0.0.1:0")
		if err != nil {
			return executionError, fmt.Errorf("bind local demo: %w", err)
		}
		defer l.Close()
		*slot = l
	}
	doc, suite, err := recipes.Demo(d.id, proxy.Addr().String(), bank.Addr().String())
	if err != nil {
		return executionError, err
	}
	settings, err := doc.Compile(d.console)
	if err != nil {
		return executionError, err
	}
	targets := map[string]url.URL{"account-application": {Scheme: "http", Host: app.Addr().String()}}
	if err := resilience.ValidateSuite(suite, doc, targets); err != nil {
		return executionError, err
	}
	client := &http.Client{
		Transport:     &http.Transport{MaxConnsPerHost: 8},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	life, stop := context.WithCancel(ctx)
	done := make(chan error, 2)
	serve := func(l net.Listener, h http.Handler) {
		s := &http.Server{
			Handler: h, ReadHeaderTimeout: time.Second, ReadTimeout: time.Second,
			WriteTimeout: time.Second, IdleTimeout: time.Second, MaxHeaderBytes: 16 << 10,
			ErrorLog: httpserver.ErrorLog(nil),
		}
		err := httpserver.Serve(life, l, s, time.Second)
		stop()
		done <- err
	}
	go serve(bank, banking.Bank())
	go serve(app, banking.Application(client, "http://"+proxy.Addr().String()+"/bank/balance"))
	defer func() {
		stop()
		if err := errors.Join(<-done, <-done); err != nil {
			result = cleanupFailure(result, err)
		}
	}()
	if d.console {
		l, err := listen(life, "tcp4", "127.0.0.1:0")
		if err != nil {
			return executionError, fmt.Errorf("bind demo console: %w", err)
		}
		defer l.Close()
		bindings := managedBindings{proxy: proxy, management: l, targets: targets, seed: &suite}
		return d.session(life, bindings, doc, settings.Server)
	}
	return withReports(d.out, d.diag, d.jsonPath, d.xmlPath, func() (resilience.Run, []byte, error) {
		fmt.Fprintln(d.diag, "Local bank demo ·", d.id)
		execution, cancel := context.WithTimeout(life, 30*time.Second)
		defer cancel()
		run, err := runPrivateTest(execution, proxy, settings.Server, doc, targets, suite, d.id, started, d.diag)
		if err == nil {
			describeDemo(d.diag, run)
		}
		return run, nil, err
	})
}

// The console has its own catalog and runs through the authenticated managed
// client so retained evidence and exports refer to the very same execution.
func (d demoOptions) session(ctx context.Context, b managedBindings, doc config.Document, server config.Server) (code exitCode, result error) {
	dir, err := os.MkdirTemp("", "stresswire-demo-")
	if err != nil {
		return executionError, fmt.Errorf("create demo state: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			result = cleanupFailure(result, err)
		}
	}()
	opts := managedOptions{database: filepath.Join(dir, "demo.db"), listen: b.management.Addr().String(), tokenFile: filepath.Join(dir, "management.token")}
	conn := connectionFlags{address: opts.listen, tokenPath: opts.tokenFile}
	ready := make(chan struct{})
	b.ready = ready
	// Keep the API reachable during bounded cancellation of an admitted run.
	life, stop := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan error, 1)
	go func() {
		done <- serveBoundManaged(life, opts, doc, server, slog.New(slog.DiscardHandler), b)
		stop()
	}()
	defer func() {
		stop()
		if err := <-done; err != nil {
			if code != executionError {
				result = cleanupFailure(result, err)
			} else {
				result = errors.Join(result, err)
			}
		}
	}()
	select {
	case <-ready:
	case <-life.Done():
		return executionError, errors.New("demo console failed to start")
	case <-ctx.Done():
		return executionError, ctx.Err()
	}
	code, err = withReports(d.out, d.diag, d.jsonPath, d.xmlPath, func() (resilience.Run, []byte, error) {
		fmt.Fprintln(d.diag, "Local bank demo ·", d.id)
		execution, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		run, raw, err := runManagedTest(execution, conn, b.seed.ID, d.id)
		if err == nil {
			describeDemo(d.diag, run)
		}
		return run, raw, err
	})
	if err != nil || (code != ok && code != inconclusive) {
		return code, err
	}
	if err := printDemoLogin(ctx, conn, d.diag); err != nil {
		return executionError, err
	}
	deadline, _ := ctx.Deadline()
	fmt.Fprintf(d.diag, "Open Run history to inspect the result. Ctrl+C stops the demo. Temporary history expires at %s.\n", deadline.Format(time.RFC3339))
	select {
	case <-life.Done():
		return executionError, errors.New("demo console stopped unexpectedly")
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return code, nil
		}
		return cancelled, ctx.Err()
	}
}

func printDemoLogin(ctx context.Context, conn connectionFlags, w io.Writer) error {
	args := []string{"--no-open", "--management", conn.address, "--token-file", conn.tokenPath}
	// Never send a bootstrap credential to redirected diagnostics.
	if f, ok := w.(*os.File); ok {
		if info, err := f.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			if err := manageCommand(ctx, "ui", flag.NewFlagSet("ui", flag.ContinueOnError), args, w, w); err != nil {
				return err
			}
		}
	}
	path := strings.ReplaceAll(conn.tokenPath, "'", "'\"'\"'")
	if runtime.GOOS == "windows" {
		path = strings.ReplaceAll(conn.tokenPath, "'", "''")
	}
	_, err := fmt.Fprintf(w, "For a fresh code in a private terminal, run stresswire ui --no-open --management %s --token-file '%s'\n", conn.address, path)
	return err
}

// Use only observed status, attributed requests and successful assertions.
// The runner deliberately does not retain response bodies.
func describeDemo(w io.Writer, run resilience.Run) {
	if len(run.Tests) != 1 || run.Tests[0].Intent != resilience.IntentVerified {
		return
	}
	test := run.Tests[0]
	for _, step := range test.Steps {
		e := step.Evidence
		if e == nil || step.Index < 0 || step.Index >= len(test.Definition.Steps) {
			continue
		}
		fmt.Fprintf(w, "%-10s Application HTTP %d", step.Kind, e.Status)
		defs := test.Definition.Steps[step.Index].Assertions
		for _, a := range step.Assertions {
			if a.State == resilience.Passed && a.Type == "json_equals" && a.Index >= 0 && a.Index < len(defs) {
				def := defs[a.Index]
				fmt.Fprintf(w, " · %s %s", strings.TrimPrefix(def.Pointer, "/"), strings.Trim(def.ValueJSON, "\""))
			}
		}
		for _, o := range e.Observations {
			if o.Service != "bank" {
				continue
			}
			switch {
			case o.Fault == "http_error" && o.Outcome == "injected" && !o.Forwarded:
				fmt.Fprint(w, " · bank HTTP 503 injected, not forwarded")
			case o.Forwarded && o.UpstreamResponded && !o.UpstreamError:
				fmt.Fprint(w, " · bank answered")
			}
		}
		if e.Correlated == 0 {
			fmt.Fprint(w, " · no attributed bank call")
		}
		fmt.Fprintln(w)
	}
	if test.Definition.ID == "outage" && exitForRun(run) == ok {
		fmt.Fprintln(w, "Verified resilience passed. The application used its fallback and recovered. Try stresswire demo --case missing-context next.")
	} else if test.Definition.ID == "missing-context" && run.State == resilience.Inconclusive {
		fmt.Fprintln(w, "This case omits the test context during the outage. A successful response alone cannot prove a bank fault or recovery. Inconclusive is expected here (exit 3).")
	}
}
