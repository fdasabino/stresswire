package resilience

import (
	"encoding/json/v2"
	"encoding/xml"
	"fmt"
	"slices"
	"strconv"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/proxy"
)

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
	Phase       string                  `json:"phase"`
	Correlated  int                     `json:"correlated"`
	Samples     int                     `json:"samples"`
	Capture     *proxy.ObservationGap   `json:"capture,omitempty"`
	Diagnostics []ObservationDiagnostic `json:"diagnostics"`
}

// JUnit encodes a run using the shared CLI and management report format.
func JUnit(run Run) ([]byte, error) {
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
	add := func(item junitCase, state State, explanation string) {
		switch state {
		case Passed:
		case Failed:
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
			truncated = truncated || step.Evidence != nil && slices.Contains(step.Evidence.Limitations, ReportSamplesTruncated)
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
				failed = failed || assertion.State == Failed
			}
		}
		if test.State != Failed || !failed {
			add(junitCase{Name: "execution", Class: class, Time: strconv.FormatFloat(test.Duration.Seconds(), 'f', 6, 64)},
				test.State, resultExplanation(test.State, ""))
		}
	}
	release := run.Cleanup == "released" || run.Cleanup == "released_on_restart"
	if !release {
		doc.Cases = append(doc.Cases, junitCase{Name: "cleanup", Class: run.Suite, Error: &junitIssue{"cleanup_failure", "Scoped cleanup was not confirmed."}})
		doc.Errors++
	}
	if run.State != Passed && run.State != Failed || len(doc.Cases) == 0 || run.State == Failed && doc.Failures == 0 {
		add(junitCase{Name: "run outcome", Class: run.Suite}, run.State, resultExplanation(run.State, run.Reason))
	}
	doc.Tests = len(doc.Cases)
	if truncated {
		doc.Properties = append(doc.Properties, junitProperty{ReportSamplesTruncated, "true"})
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

func resultExplanation(state State, reason string) string {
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
	case ReportSizeLimitReason:
		return "The complete run report exceeded the storage limit."
	}
	switch state {
	case Failed:
		return "The recorded result did not match the test definition."
	case Inconclusive:
		return "Required test evidence was insufficient."
	case Cancelled:
		return "Execution was cancelled."
	case TimedOut:
		return "Execution reached its deadline."
	case Queued, Running:
		return "Execution did not record a terminal outcome."
	default:
		return "Execution could not complete."
	}
}
