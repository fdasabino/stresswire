package main

import (
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/proxy"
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

type junitSuite struct {
	XMLName    xml.Name        `xml:"testsuite"`
	Name       string          `xml:"name,attr"`
	Time       string          `xml:"time,attr"`
	Tests      int             `xml:"tests,attr"`
	Failures   int             `xml:"failures,attr"`
	Errors     int             `xml:"errors,attr"`
	Properties []junitProperty `xml:"properties>property"`
	Cases      []junitCase     `xml:"testcase"`
}

type junitProperty struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type junitCase struct {
	Name    string      `xml:"name,attr"`
	Class   string      `xml:"classname,attr"`
	Time    string      `xml:"time,attr,omitempty"`
	Failure *junitIssue `xml:"failure,omitempty"`
	Error   *junitIssue `xml:"error,omitempty"`
}

type junitIssue struct {
	Type    string `xml:"type,attr"`
	Message string `xml:"message,attr"`
}

type junitStepDiagnostics struct {
	Phase       string                             `json:"phase"`
	Correlated  int                                `json:"correlated"`
	Samples     int                                `json:"samples"`
	Capture     *proxy.ObservationGap              `json:"capture,omitempty"`
	Diagnostics []resilience.ObservationDiagnostic `json:"diagnostics"`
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

func junit(run resilience.Run) ([]byte, error) {
	doc := junitSuite{Name: run.Suite, Time: strconv.FormatFloat(run.Duration.Seconds(), 'f', 6, 64)}
	doc.Properties = []junitProperty{
		{"run_id", strconv.FormatUint(run.ID, 10)},
		{"definition_revision", strconv.FormatUint(run.DefinitionRevision, 10)},
		{"catalog_revision", strconv.FormatUint(run.CatalogRevision, 10)},
		{"outcome", string(run.State)},
		{"cleanup", run.Cleanup},
	}
	truncated := false
	hasDiagnostics := false
	add := func(item junitCase, state resilience.State, explanation string) {
		switch state {
		case resilience.Passed:
		case resilience.Failed:
			item.Failure = &junitIssue{string(state), explanation}
			doc.Failures++
		default:
			item.Error = &junitIssue{string(state), explanation}
			doc.Errors++
		}
		doc.Cases = append(doc.Cases, item)
	}
	for _, test := range run.Tests {
		failed := false
		class := run.Suite + "." + test.Definition.ID
		if test.Intent != "" {
			prefix := "case." + test.Definition.ID
			doc.Properties = append(doc.Properties,
				junitProperty{prefix + ".intent", string(test.Intent)},
				junitProperty{prefix + ".outcome", string(test.State)})
		}
		for _, step := range test.Steps {
			truncated = truncated || step.Evidence != nil && slices.Contains(step.Evidence.Limitations, resilience.ReportSamplesTruncated)
			if e := step.Evidence; e != nil && len(e.Diagnostics) != 0 {
				body, err := json.Marshal(junitStepDiagnostics{
					Phase: step.Kind, Correlated: e.Correlated, Samples: len(e.Observations),
					Capture: e.Capture, Diagnostics: e.Diagnostics,
				}, config.JSONOptions())
				if err != nil {
					return nil, err
				}
				name := fmt.Sprintf("case.%s.step.%d.diagnostics", test.Definition.ID, step.Index+1)
				doc.Properties = append(doc.Properties, junitProperty{name, string(body)})
				hasDiagnostics = true
			}
			for _, assertion := range step.Assertions {
				name := fmt.Sprintf("%s %d · %s %d", step.Kind, step.Index+1, assertion.Type, assertion.Index+1)
				add(junitCase{Name: name, Class: class}, assertion.State, resultExplanation(assertion.State, assertion.Reason))
				failed = failed || assertion.State == resilience.Failed
			}
		}
		if test.State != resilience.Failed || !failed {
			add(junitCase{Name: "execution", Class: class, Time: strconv.FormatFloat(test.Duration.Seconds(), 'f', 6, 64)},
				test.State, resultExplanation(test.State, ""))
		}
	}
	release := run.Cleanup == "released" || run.Cleanup == "released_on_restart"
	if !release {
		doc.Cases = append(doc.Cases, junitCase{Name: "cleanup", Class: run.Suite, Error: &junitIssue{"cleanup_failure", "Scoped cleanup was not confirmed."}})
		doc.Errors++
	}
	if run.State != resilience.Passed && run.State != resilience.Failed || len(doc.Cases) == 0 || run.State == resilience.Failed && doc.Failures == 0 {
		add(junitCase{Name: "run outcome", Class: run.Suite}, run.State, resultExplanation(run.State, run.Reason))
	}
	doc.Tests = len(doc.Cases)
	if truncated {
		doc.Properties = append(doc.Properties, junitProperty{resilience.ReportSamplesTruncated, "true"})
	}
	if hasDiagnostics {
		for _, item := range run.DiagnosticGuidance {
			doc.Properties = append(doc.Properties, junitProperty{"diagnostic_guidance." + item.Code, item.Guidance})
		}
	}
	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(append([]byte(xml.Header), body...), '\n'), nil
}

func resultExplanation(state resilience.State, reason string) string {
	switch reason {
	case "no_correlated_service_requests", "no_correlated_proxy_events":
		return "No dependency requests were attributed to this step."
	case "incomplete_proxy_observation", "proxy_observation_gap":
		return "The scoped proxy observations were incomplete."
	case "expected_fault_not_observed":
		return "The intended dependency was exercised without the expected fault."
	case "insufficient_fault_evidence":
		return "Attributed requests did not establish whether the expected fault was applied."
	case "missing_fault_or_restored_dependency_evidence":
		return "The run could not establish both fault injection and restored dependency behavior."
	case "process_interrupted":
		return "Stresswire stopped before the run completed."
	case resilience.ReportSizeLimitReason:
		return "The complete run report exceeded the storage limit."
	}
	switch state {
	case resilience.Failed:
		return "The recorded result did not match the test definition."
	case resilience.Inconclusive:
		return "Required test evidence was insufficient."
	case resilience.Cancelled:
		return "Execution was cancelled."
	case resilience.TimedOut:
		return "Execution reached its deadline."
	case resilience.Queued, resilience.Running:
		return "Execution did not record a terminal outcome."
	default:
		return "Execution could not complete."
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
		body, err = junit(run)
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
