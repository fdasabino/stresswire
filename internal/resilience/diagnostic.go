package resilience

import (
	"slices"

	"github.com/fdasabino/stresswire/internal/faults"
)

const (
	DiagnosticMissingAttribution  = "no_correlated_service_requests"
	DiagnosticUnexpectedService   = "unexpected_dependency_service"
	DiagnosticAbsentFault         = "expected_fault_not_observed"
	DiagnosticInsufficientFault   = "insufficient_fault_evidence"
	DiagnosticIncompleteCapture   = "incomplete_proxy_observation"
	DiagnosticObservationOverflow = "observation_overflow"
	DiagnosticPendingCompletions  = "pending_dependency_completions"
	DiagnosticMissingRecovery     = "missing_fault_or_restored_dependency_evidence"
)

// ObservationDiagnostic describes captured facts for a step. An absent count
// means the diagnosis applies to the whole observation window.
type ObservationDiagnostic struct {
	Code                        string      `json:"code"`
	ExpectedService             string      `json:"expected_service,omitempty"`
	ExpectedServiceObservations *int        `json:"expected_service_observations,omitempty"`
	ObservedService             string      `json:"observed_service,omitempty"`
	ExpectedFault               faults.Type `json:"expected_fault,omitempty"`
	ObservedFault               faults.Type `json:"observed_fault,omitempty"`
}

type DiagnosticHelp struct {
	Code     string `json:"code"`
	Guidance string `json:"guidance"`
}

func diagnosticGuidance() []DiagnosticHelp {
	return []DiagnosticHelp{
		{DiagnosticMissingAttribution, "No completions for the expected dependency were attributed. Check the proxy route, test context forwarding, and observation window. The cause is unknown."},
		{DiagnosticUnexpectedService, "The capture contains a different configured service and no completions for the expected service. Check the client's dependency URL and proxy route."},
		{DiagnosticAbsentFault, "The capture shows forwarding or a different fault decision for the expected service. Check the active scenario, rule match, and probability."},
		{DiagnosticInsufficientFault, "The captured requests could not establish whether the fault was applied. Check proxy admission and whether the synthetic response completed."},
		{DiagnosticIncompleteCapture, "The private capture was incomplete. Review the overflow and pending counts before drawing conclusions about missing events."},
		{DiagnosticObservationOverflow, "Some completions exceeded the capture limit. Reduce traffic or retries during this request step."},
		{DiagnosticPendingCompletions, "Admitted requests were unfinished at window close. Check asynchronous work and allow a longer observation window when appropriate."},
		{DiagnosticMissingRecovery, "Recovery requires evidence of the earlier fault and a restored dependency response. Check the fault step, deactivation, and test context on verification calls."},
		{ReportSamplesTruncated, "Only a subset of captured completions is shown. Use the complete captured count and recorded assertion outcomes."},
	}
}

// MarkSamplesTruncated preserves the older limitation marker for all reports.
// Storage can call it on a copy without changing the execution evidence.
func (e *Evidence) MarkSamplesTruncated(diagnostics bool) {
	if slices.Contains(e.Limitations, ReportSamplesTruncated) {
		return
	}
	e.Limitations = append(slices.Clone(e.Limitations), ReportSamplesTruncated)
	if diagnostics {
		e.Diagnostics = append(slices.Clone(e.Diagnostics), ObservationDiagnostic{Code: ReportSamplesTruncated})
	}
}

func (data assertions) diagnose(evidence *Evidence, step Step, results []AssertionResult, scenarioService string) {
	if data.gap.Incomplete() {
		evidence.Capture = &data.gap
		evidence.Diagnostics = append(evidence.Diagnostics, ObservationDiagnostic{Code: DiagnosticIncompleteCapture})
		if data.gap.Overflow != 0 {
			evidence.Diagnostics = append(evidence.Diagnostics, ObservationDiagnostic{Code: DiagnosticObservationOverflow})
		}
		if data.gap.Pending != 0 {
			evidence.Diagnostics = append(evidence.Diagnostics, ObservationDiagnostic{Code: DiagnosticPendingCompletions})
		}
	}
	for i, result := range results {
		definition := step.Assertions[i]
		code, service := result.Reason, definition.Service
		switch {
		case code == DiagnosticMissingRecovery:
			service = scenarioService
		case definition.Type == "recovered" && result.State == Failed && data.verifiedService != "" && !data.hasVerifiedRecoveryEvidence():
			code, service = DiagnosticMissingRecovery, data.verifiedService
		case definition.Type == "fault_injected" && result.State == Failed:
			code = DiagnosticAbsentFault
		}
		switch code {
		case DiagnosticMissingAttribution, DiagnosticAbsentFault, DiagnosticInsufficientFault, DiagnosticMissingRecovery:
			data.diagnoseDependency(evidence, code, service, faults.Type(definition.Fault))
		}
	}
}

func (data exchange) diagnoseDependency(evidence *Evidence, code, service string, expectedFault faults.Type) {
	diagnostic := ObservationDiagnostic{Code: code, ExpectedService: service}
	var otherService string
	if service != "" {
		count := 0
		reachedDecision := false
		for _, event := range data.events {
			request := event.Request
			if request.Service == service {
				count++
				reachedDecision = reachedDecision || request.Forwarded || request.Fault != ""
				if code == DiagnosticAbsentFault && diagnostic.ObservedFault == "" &&
					request.Fault != "" && request.Fault != expectedFault {
					diagnostic.ObservedFault = request.Fault
				}
			} else if otherService == "" {
				otherService = request.Service
			}
		}
		diagnostic.ExpectedServiceObservations = &count
		if code == DiagnosticAbsentFault && !reachedDecision {
			diagnostic.Code = DiagnosticInsufficientFault
		}
	}
	if code == DiagnosticMissingRecovery && diagnostic.ExpectedServiceObservations != nil &&
		*diagnostic.ExpectedServiceObservations == 0 && !data.gap.Incomplete() {
		evidence.addDiagnostic(diagnostic)
		diagnostic.Code = DiagnosticMissingAttribution
	}
	switch diagnostic.Code {
	case DiagnosticAbsentFault, DiagnosticInsufficientFault:
		diagnostic.ExpectedFault = expectedFault
	case DiagnosticMissingAttribution:
		if otherService != "" {
			diagnostic.Code, diagnostic.ObservedService = DiagnosticUnexpectedService, otherService
		}
	}
	evidence.addDiagnostic(diagnostic)
}

func (evidence *Evidence) addDiagnostic(diagnostic ObservationDiagnostic) {
	if !slices.ContainsFunc(evidence.Diagnostics, func(recorded ObservationDiagnostic) bool {
		return recorded.Code == diagnostic.Code && recorded.ExpectedService == diagnostic.ExpectedService &&
			recorded.ExpectedFault == diagnostic.ExpectedFault
	}) {
		evidence.Diagnostics = append(evidence.Diagnostics, diagnostic)
	}
}
