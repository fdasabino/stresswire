package resilience

import (
	"errors"
	"slices"
	"time"

	"github.com/fdasabino/stresswire/internal/faults"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

var ErrReportTooLarge = errors.New("resilience report exceeds storage limit")

const (
	ReportSizeLimitReason  = "report_size_limit"
	ReportSamplesTruncated = "report_observation_samples_truncated"
)

type State string

const (
	Queued         State = "queued"
	Running        State = "running"
	Passed         State = "passed"
	Failed         State = "failed"
	Cancelled      State = "cancelled"
	TimedOut       State = "timed_out"
	ExecutionError State = "execution_error"
	Inconclusive   State = "inconclusive"
)

type Run struct {
	ID                 uint64           `json:"id"`
	Suite              string           `json:"suite"`
	DefinitionRevision uint64           `json:"definition_revision"`
	CatalogRevision    uint64           `json:"catalog_revision"`
	State              State            `json:"state"`
	QueuedAt           time.Time        `json:"queued_at"`
	StartedAt          time.Time        `json:"started_at,omitzero"`
	CompletedAt        time.Time        `json:"completed_at,omitzero"`
	Duration           time.Duration    `json:"duration,omitzero"`
	Reason             string           `json:"reason,omitzero"`
	Cleanup            string           `json:"cleanup"`
	Tests              []TestResult     `json:"tests"`
	DiagnosticGuidance []DiagnosticHelp `json:"diagnostic_guidance,omitempty"`
}

func (r Run) HasObservation(id uint64) bool {
	for _, test := range r.Tests {
		for _, step := range test.Steps {
			if step.Evidence != nil && slices.ContainsFunc(step.Evidence.Observations, func(sample ProxyEvidence) bool {
				return sample.RequestID == id
			}) {
				return true
			}
		}
	}
	return false
}

// ReportSizeFailure retains run metadata and case definitions when the
// recorded step results cannot be persisted.
func (r Run) ReportSizeFailure() Run {
	r.State, r.Reason = ExecutionError, ReportSizeLimitReason
	r.Tests = slices.Clone(r.Tests)
	for i := range r.Tests {
		r.Tests[i].State = ExecutionError
		r.Tests[i].Steps = nil
	}
	return r
}

type RunSummary struct {
	ID                 uint64        `json:"id"`
	Suite              string        `json:"suite"`
	DefinitionRevision uint64        `json:"definition_revision"`
	State              State         `json:"state"`
	QueuedAt           time.Time     `json:"queued_at"`
	CompletedAt        time.Time     `json:"completed_at,omitzero"`
	Duration           time.Duration `json:"duration,omitzero"`
	Cleanup            string        `json:"cleanup"`
	History            *RunHistory   `json:"history,omitempty"`
}

// RunHistory is the compact projection of the recorded cases and assertions.
type RunHistory struct {
	StartedAt  time.Time     `json:"started_at,omitzero"`
	CaseID     string        `json:"case_id,omitempty"`
	CaseCount  int           `json:"case_count"`
	Intents    []CaseIntent  `json:"intents"`
	Assertions map[State]int `json:"assertions"`
}

type TestResult struct {
	Definition      Test          `json:"definition"`
	Intent          CaseIntent    `json:"intent,omitempty"`
	ScenarioService string        `json:"scenario_service,omitempty"`
	ScenarioDigest  string        `json:"scenario_digest,omitempty"`
	State           State         `json:"state"`
	StartedAt       time.Time     `json:"started_at,omitzero"`
	CompletedAt     time.Time     `json:"completed_at,omitzero"`
	Duration        time.Duration `json:"duration,omitzero"`
	Steps           []StepResult  `json:"steps"`
}

type StepResult struct {
	Index      int               `json:"index"`
	Kind       string            `json:"kind"`
	State      State             `json:"state"`
	Duration   time.Duration     `json:"duration"`
	Reason     string            `json:"reason,omitzero"`
	Evidence   *Evidence         `json:"evidence,omitempty"`
	Assertions []AssertionResult `json:"assertions"`
}

type Evidence struct {
	Status       int                     `json:"status,omitzero"`
	Duration     time.Duration           `json:"duration,omitzero"`
	Correlated   int                     `json:"correlated"`
	Limitations  []string                `json:"limitations"`
	Observations []ProxyEvidence         `json:"observations"`
	Capture      *proxy.ObservationGap   `json:"capture,omitempty"`
	Diagnostics  []ObservationDiagnostic `json:"diagnostics,omitempty"`
}

type ProxyEvidence struct {
	RequestID         uint64            `json:"request_id"`
	Service           string            `json:"service"`
	Fault             faults.Type       `json:"fault,omitzero"`
	FaultAfter        *time.Duration    `json:"fault_after,omitempty"`
	Outcome           telemetry.Outcome `json:"outcome"`
	Forwarded         bool              `json:"forwarded"`
	UpstreamResponded bool              `json:"upstream_responded"`
	UpstreamError     bool              `json:"upstream_error"`
}

type AssertionResult struct {
	Index          int            `json:"index"`
	Type           string         `json:"type"`
	State          State          `json:"state"`
	Reason         string         `json:"reason,omitzero"`
	ObservedStatus int            `json:"observed_status,omitzero"`
	ObservedCount  *int           `json:"observed_count,omitempty"`
	ObservedTime   *time.Duration `json:"observed_duration,omitempty"`
}
