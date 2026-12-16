package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/resilience"
)

const reportLimit = 512 * 1024

func writeJSON(out io.Writer, value any) error {
	body, err := json.Marshal(value, config.JSONOptions())
	if err != nil {
		return err
	}
	_, err = out.Write(append(body, '\n'))
	return err
}

func terminal(run resilience.Run) bool {
	return run.State != resilience.Queued && run.State != resilience.Running
}

func exitForRun(run resilience.Run) exitCode {
	if run.Cleanup != "released" && run.Cleanup != "released_on_restart" {
		return cleanupError
	}
	switch run.State {
	case resilience.Passed:
		for _, test := range run.Tests {
			if test.State != resilience.Passed {
				return executionError
			}
			for _, step := range test.Steps {
				for _, assertion := range step.Assertions {
					if assertion.State != resilience.Passed {
						return executionError
					}
				}
			}
		}
		if len(run.Tests) > 0 {
			return ok
		}
	case resilience.Failed:
		return assertionFailed
	case resilience.Inconclusive:
		return inconclusive
	case resilience.Cancelled:
		return cancelled
	case resilience.TimedOut:
		return timedOut
	}
	return executionError
}

func writeDiagnostics(out io.Writer, run resilience.Run) {
	for _, test := range run.Tests {
		for _, step := range test.Steps {
			evidence := step.Evidence
			if evidence == nil || len(evidence.Diagnostics) == 0 {
				continue
			}
			fmt.Fprintf(out, "Case %s · %s %d · %d captured · %d samples", test.Definition.ID, step.Kind, step.Index+1,
				evidence.Correlated, len(evidence.Observations))
			if capture := evidence.Capture; capture != nil {
				fmt.Fprintf(out, " · %d overflowed · %d pending at close", capture.Overflow, capture.Pending)
			}
			fmt.Fprintln(out)
			for _, diagnostic := range evidence.Diagnostics {
				fmt.Fprintf(out, "  %s", diagnostic.Code)
				if diagnostic.ExpectedServiceObservations != nil {
					fmt.Fprintf(out, " · expected service %s (%d captured)", diagnostic.ExpectedService, *diagnostic.ExpectedServiceObservations)
				}
				if diagnostic.ObservedService != "" {
					fmt.Fprintf(out, " · observed service %s", diagnostic.ObservedService)
				}
				if diagnostic.ExpectedFault != "" {
					fmt.Fprintf(out, " · expected fault %s", diagnostic.ExpectedFault)
				}
				if diagnostic.ObservedFault != "" {
					fmt.Fprintf(out, " · observed fault %s", diagnostic.ObservedFault)
				}
				for _, item := range run.DiagnosticGuidance {
					if item.Code == diagnostic.Code {
						fmt.Fprintf(out, " · %s", item.Guidance)
						break
					}
				}
				fmt.Fprintln(out)
			}
		}
	}
}

func exportRun(out io.Writer, path, format string, run resilience.Run, original []byte) error {
	var body []byte
	var err error
	switch format {
	case "json":
		body = original
		if body == nil {
			body, err = json.Marshal(run, config.JSONOptions())
		}
		body = append(body, '\n')
	case "junit":
		body, err = resilience.JUnit(run)
	default:
		return invalid(errors.New("report format must be json or junit"))
	}
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	if path == "-" {
		_, err = out.Write(body)
	} else {
		err = createFile(path, body)
	}
	if err != nil {
		return fmt.Errorf("write %s report: %w", format, err)
	}
	return nil
}
