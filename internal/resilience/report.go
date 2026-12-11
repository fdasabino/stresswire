package resilience

import (
	"time"

	"github.com/stresswire/stresswire/internal/faults"
	"github.com/stresswire/stresswire/internal/telemetry"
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
	ID                 uint64        `json:"id"`
	Suite              string        `json:"suite"`
	DefinitionRevision uint64        `json:"definition_revision"`
	CatalogRevision    uint64        `json:"catalog_revision"`
	State              State         `json:"state"`
	QueuedAt           time.Time     `json:"queued_at"`
	StartedAt          time.Time     `json:"started_at,omitzero"`
	CompletedAt        time.Time     `json:"completed_at,omitzero"`
	Duration           time.Duration `json:"duration,omitzero"`
	Reason             string        `json:"reason,omitzero"`
	Cleanup            string        `json:"cleanup"`
	Tests              []TestResult  `json:"tests"`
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
}

type TestResult struct {
	Definition      Test          `json:"definition"`
	ScenarioService string        `json:"scenario_service"`
	ScenarioDigest  string        `json:"scenario_digest"`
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
	Status       int             `json:"status,omitzero"`
	Duration     time.Duration   `json:"duration,omitzero"`
	Correlated   int             `json:"correlated"`
	Limitations  []string        `json:"limitations"`
	Observations []ProxyEvidence `json:"observations"`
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
