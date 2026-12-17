package main

import (
	"context"
	"database/sql"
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
	"strconv"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/control"
	"github.com/fdasabino/stresswire/internal/management"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/resilience"
	"github.com/fdasabino/stresswire/internal/storage"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

func testCommand(parent context.Context, flags *flag.FlagSet, args []string, out, diag io.Writer) (code exitCode, result error) {
	var project projectFlags
	project.bind(flags)
	var connection connectionFlags
	connection.bind(flags)
	suiteID := flags.String("suite", "", "existing suite ID in the managed instance")
	testID := flags.String("case", "", "select one test case ID")
	deadline := flags.Duration("timeout", 2*time.Minute, "maximum wait for startup and execution, up to 10m")
	jsonPath := flags.String("json", "-", "new JSON report file, - for stdout, or an empty value to disable")
	xmlPath := flags.String("junit", "", "new JUnit report file or - for stdout")
	if parsed, err := parseFlags(flags, args); !parsed {
		return ok, err
	}
	if *deadline <= 0 || *deadline > 10*time.Minute || *testID != "" && !resilience.ValidID(*testID) {
		return invalidInput, invalid(errors.New("--timeout must be positive and at most 10m; --case must be an identifier"))
	}
	managed := connection.address != "" || connection.tokenPath != "" || *suiteID != ""
	if managed && (!resilience.ValidID(*suiteID) || project != (projectFlags{})) ||
		!managed && (project.configPath == "" || project.targetsPath == "" || project.suitePath == "") {
		return invalidInput, invalid(errors.New("choose --config, --targets and --suite-file, or --management, --token-file and --suite"))
	}

	return withReports(out, diag, *jsonPath, *xmlPath, func() (resilience.Run, []byte, error) {
		ctx, cancel := context.WithTimeout(parent, *deadline)
		defer cancel()
		if managed {
			return runManagedTest(ctx, connection, *suiteID, *testID)
		}
		report, err := runStandaloneTest(ctx, project, *testID, diag)
		return report, nil, err
	})
}

func withReports(out, diag io.Writer, jsonPath, xmlPath string, execute func() (resilience.Run, []byte, error)) (code exitCode, result error) {
	if jsonPath != "" && filepath.Clean(jsonPath) == filepath.Clean(xmlPath) {
		return invalidInput, invalid(errors.New("JSON and JUnit require separate output destinations"))
	}
	// Reserve create-only destinations before a suite can call the application.
	reports := make(map[string]*os.File, 2)
	defer func() {
		for path, file := range reports {
			result = errors.Join(result, file.Close(), os.Remove(path))
		}
	}()
	for _, path := range []string{jsonPath, xmlPath} {
		if path == "" || path == "-" {
			continue
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return executionError, fmt.Errorf("reserve report: %w", err)
		}
		reports[path] = file
	}
	writeReport := func(path, format string, run resilience.Run, original []byte) error {
		file := reports[path]
		if file == nil {
			return exportRun(out, path, format, run, original)
		}
		if err := exportRun(file, "-", format, run, original); err != nil {
			return err
		}
		delete(reports, path)
		if err := file.Close(); err != nil {
			return errors.Join(err, os.Remove(path))
		}
		return nil
	}

	report, raw, err := execute()
	outcome := ok
	if report.ID != 0 && terminal(report) {
		outcome = exitForRun(report)
		var writeErr error
		if jsonPath != "" {
			writeErr = writeReport(jsonPath, "json", report, raw)
		}
		if xmlPath != "" {
			xmlReport := report
			var commandErr cliError
			if errors.As(err, &commandErr) && commandErr.code == cleanupError {
				xmlReport.Cleanup = "recovery_required"
			}
			writeErr = errors.Join(writeErr, writeReport(xmlPath, "junit", xmlReport, nil))
		}
		fmt.Fprintf(diag, "Run %d · %s · cleanup %s\n", report.ID, report.State, report.Cleanup)
		writeDiagnostics(diag, report)
		if writeErr != nil {
			if outcome != cleanupError {
				outcome = executionError
			}
			err = errors.Join(err, cliError{outcome, writeErr})
		}
	}
	return outcome, err
}

func runStandaloneTest(ctx context.Context, project projectFlags, selected string, diag io.Writer) (report resilience.Run, result error) {
	started := time.Now()
	document, err := config.LoadDocument(project.configPath)
	if err != nil {
		return report, invalid(err)
	}
	settings, err := document.Compile(false)
	if err != nil {
		return report, invalid(err)
	}
	if !management.LoopbackAddress(settings.Server.Listen) {
		return report, invalid(errors.New("standalone test requires a numeric loopback proxy address"))
	}
	targets, err := resilience.LoadTargets(project.targetsPath)
	if err != nil {
		return report, invalid(err)
	}
	suite, err := loadSuite(project.suitePath)
	if err != nil {
		return report, invalid(err)
	}
	if err := resilience.ValidateSuite(suite, document, targets); err != nil {
		return report, invalid(err)
	}

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", settings.Server.Listen)
	if err != nil {
		return report, fmt.Errorf("bind standalone proxy; check that its configured port is free: %w", err)
	}
	defer listener.Close()
	return runPrivateTest(ctx, listener, settings.Server, document, targets, suite, selected, started, diag)
}

// database/sql can finish an automatic rollback before Commit sees cancellation.
// Retain the transaction error and any explicit cleanup failure alongside the cause.
func privateRunError(ctx context.Context, err error) error {
	if errors.Is(err, sql.ErrTxDone) && ctx.Err() != nil {
		return errors.Join(ctx.Err(), err)
	}
	return err
}

func runPrivateTest(ctx context.Context, listener net.Listener, server config.Server, document config.Document, targets map[string]url.URL, suite resilience.Suite, selected string, started time.Time, diag io.Writer) (report resilience.Run, result error) {
	defer func() { result = privateRunError(ctx, result) }()
	directory, err := os.MkdirTemp("", "stresswire-run-")
	if err != nil {
		return report, fmt.Errorf("create private test state: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(directory); err != nil {
			result = cleanupFailure(result, errors.New("could not remove private test state"))
		}
	}()
	store, err := storage.Open(ctx, filepath.Join(directory, "test.db"))
	if err != nil {
		return report, err
	}
	defer func() {
		if err := store.Close(); err != nil {
			result = cleanupFailure(result, err)
		}
	}()
	logger := slog.New(slog.NewJSONHandler(diag, nil))
	recorder := telemetry.New(nil)
	controller, handler, err := control.New(ctx, store, document, recorder, nil)
	if err != nil {
		return report, err
	}
	record, err := store.WriteSuite(ctx, suite, 0)
	if err != nil {
		return report, err
	}

	life, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	runner := resilience.NewRunner(life, store, handler, func() (config.Document, uint64) {
		view := controller.View()
		return view.Document, view.Revision.ID
	}, targets, nil, logger)
	served := make(chan error, 1)
	go func() { served <- proxy.Serve(life, listener, server, handler, logger) }()
	defer func() {
		stop()
		if err := <-served; err != nil {
			result = cleanupFailure(result, err)
		}
	}()

	probe, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", listener.Addr().String())
	if err != nil {
		return report, fmt.Errorf("standalone proxy readiness: %w", err)
	}
	probe.Close()
	fmt.Fprintf(diag, "Standalone proxy ready at %s in %s\n", listener.Addr(), time.Since(started).Round(time.Microsecond))

	id, err := runner.Start(ctx, record, selected)
	if err != nil {
		if errors.Is(err, resilience.ErrInvalid) || errors.Is(err, resilience.ErrNotFound) {
			return report, invalid(err)
		}
		return report, err
	}
	read := func(ctx context.Context) (resilience.Run, error) {
		run, err := store.Run(ctx, id)
		if runner.NeedsRecovery(id) {
			return run, errors.New("runner could not commit the final outcome")
		}
		return run, err
	}
	report, err = waitRun(ctx, read)
	if err != nil {
		runner.Cancel(id)
	}
	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if shutdownErr := runner.Shutdown(drain); shutdownErr != nil {
		return report, cleanupFailure(err, shutdownErr)
	}
	if err != nil {
		finished, readErr := read(drain)
		if readErr != nil || !terminal(finished) {
			return report, cleanupFailure(err, errors.New("no committed terminal outcome after shutdown"))
		}
		return finished, err
	}
	return report, nil
}

func waitRun(ctx context.Context, read func(context.Context) (resilience.Run, error)) (resilience.Run, error) {
	ticker := time.NewTicker(75 * time.Millisecond)
	defer ticker.Stop()
	for {
		run, err := read(ctx)
		if err != nil || terminal(run) {
			return run, err
		}
		select {
		case <-ctx.Done():
			return run, ctx.Err()
		case <-ticker.C:
		}
	}
}

func cleanupFailure(previous, err error) error {
	return cliError{cleanupError, errors.Join(fmt.Errorf("test cleanup could not be confirmed: %w", err), previous)}
}

func runManagedTest(ctx context.Context, opts connectionFlags, suite, selected string) (resilience.Run, []byte, error) {
	var empty resilience.Run
	client, err := opts.connect()
	if err != nil {
		return empty, nil, err
	}
	defer client.http.CloseIdleConnections()
	initial, _, err := client.status(ctx)
	if err != nil {
		return empty, nil, err
	}
	path := "/test-suites/" + suite
	definition, headers, err := client.request(ctx, http.MethodGet, path, "")
	if err != nil {
		return empty, nil, err
	}
	record, err := responseData[resilience.SuiteRecord](definition)
	if err != nil {
		return empty, nil, err
	}
	tag := `"suite-` + strconv.FormatUint(record.Revision, 10) + `"`
	if record.Suite.ID != suite || record.Revision == 0 || tag != headers.Get("ETag") {
		return empty, nil, errors.New("management returned an invalid saved suite revision")
	}
	if selected != "" {
		path += "/tests/" + selected
	}
	if err := ctx.Err(); err != nil {
		return empty, nil, err
	}
	// Once the request has been sent, allow its bounded response to return
	// the run ID even when a signal arrives just after admission.
	body, _, err := client.request(context.WithoutCancel(ctx), http.MethodPost, path+"/run", tag)
	var rejected managementError
	if errors.As(err, &rejected) {
		if rejected.status == 404 || rejected.status == 422 {
			return empty, nil, invalid(err)
		}
		return empty, nil, err
	}
	id, decodeErr := responseData[struct {
		ID uint64 `json:"id"`
	}](body)
	if err != nil || decodeErr != nil || id.ID == 0 {
		return empty, nil, errors.New("run admission could not be confirmed; inspect the instance history before retrying")
	}

	verifyProcess := func(ctx context.Context) error {
		status, _, err := client.status(ctx)
		if err == nil && status.Process != initial.Process {
			return errors.New("management process changed during execution")
		}
		return err
	}
	read := func(ctx context.Context) (resilience.Run, error) {
		if err := verifyProcess(ctx); err != nil {
			return empty, err
		}
		value, _, err := client.request(ctx, http.MethodGet, runAPIPath(id.ID), "")
		if err != nil {
			return empty, err
		}
		run, err := responseData[resilience.Run](value)
		if err == nil && (run.ID != id.ID || run.Suite != suite || run.Cleanup == "recovery_required") {
			return empty, errors.New("management could not confirm the admitted run and cleanup")
		}
		return run, err
	}
	_, err = waitRun(ctx, read)
	if err == nil {
		fetch, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := verifyProcess(fetch); err != nil {
			return empty, nil, err
		}
		return client.report(fetch, id.ID)
	}
	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), 6*time.Second)
	defer cancel()
	if checkErr := verifyProcess(drain); checkErr != nil {
		return empty, nil, cleanupFailure(err, checkErr)
	}
	_, _, cancelErr := client.request(drain, http.MethodPost, runAPIPath(id.ID)+"/cancel", "")
	if cancelErr != nil && (!errors.As(cancelErr, &rejected) || rejected.status != http.StatusConflict) {
		return empty, nil, cleanupFailure(err, cancelErr)
	}
	if _, waitErr := waitRun(drain, read); waitErr != nil {
		return empty, nil, cleanupFailure(err, waitErr)
	}
	report, raw, reportErr := client.report(drain, id.ID)
	if reportErr != nil {
		return report, raw, errors.Join(err, reportErr)
	}
	return report, raw, err
}
