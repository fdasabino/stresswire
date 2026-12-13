package resilience

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/faults"
	"github.com/fdasabino/stresswire/internal/security"
	"go.yaml.in/yaml/v3"
)

const (
	Version            = 1
	MaxDefinitionBytes = 32 << 10
	MaxSuites          = 32
	MaxTests           = 8
	MaxSteps           = 16
	MaxAssertions      = 32
	MaxReportBytes     = 256 << 10
	RevisionRetention  = 64
	RunRetention       = 64
)

var (
	ErrInvalid  = errors.New("invalid resilience definition")
	ErrNotFound = errors.New("resilience resource not found")
	ErrConflict = errors.New("resilience resource conflict")
	ErrRevision = errors.New("suite revision conflict")
	ErrCapacity = errors.New("resilience capacity exceeded")
	ErrDisabled = errors.New("test execution is disabled")
)

type Suite struct {
	Version int    `json:"version" yaml:"version"`
	ID      string `json:"id" yaml:"id"`
	Tests   []Test `json:"tests" yaml:"tests"`
}

type CaseIntent string

const (
	IntentLegacy          CaseIntent = "legacy"
	IntentApplicationOnly CaseIntent = "application_only"
	IntentVerified        CaseIntent = "verified"
)

func (intent *CaseIntent) UnmarshalText(text []byte) error {
	value := CaseIntent(text)
	switch value {
	case IntentLegacy, IntentApplicationOnly, IntentVerified:
		*intent = value
		return nil
	default:
		return errors.New("intent must be legacy, application_only or verified")
	}
}

func (intent *CaseIntent) UnmarshalJSON(raw []byte) error {
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	return intent.UnmarshalText([]byte(value))
}

type Test struct {
	ID       string        `json:"id" yaml:"id"`
	Target   string        `json:"target" yaml:"target"`
	Scenario string        `json:"scenario,omitempty" yaml:"scenario,omitempty"`
	Intent   CaseIntent    `json:"intent,omitempty" yaml:"intent,omitempty"`
	Timeout  time.Duration `json:"timeout" yaml:"timeout"`
	Steps    []Step        `json:"steps" yaml:"steps"`
}

func (t Test) caseIntent() CaseIntent {
	if t.Intent == "" {
		return IntentLegacy
	}
	return t.Intent
}

type Step struct {
	Kind       string        `json:"kind" yaml:"kind"`
	Method     string        `json:"method,omitzero" yaml:"method,omitempty"`
	Path       string        `json:"path,omitzero" yaml:"path,omitempty"`
	Timeout    time.Duration `json:"timeout,omitzero" yaml:"timeout,omitempty"`
	ObserveFor time.Duration `json:"observe_for,omitzero" yaml:"observe_for,omitempty"`
	Wait       time.Duration `json:"duration,omitzero" yaml:"duration,omitempty"`
	Assertions []Assertion   `json:"assertions,omitempty" yaml:"assertions,omitempty"`
}

type Assertion struct {
	Type      string        `json:"type" yaml:"type"`
	Status    int           `json:"status,omitzero" yaml:"status,omitempty"`
	Statuses  []int         `json:"statuses,omitempty" yaml:"statuses,omitempty"`
	Threshold time.Duration `json:"threshold,omitzero" yaml:"threshold,omitempty"`
	Header    string        `json:"header,omitzero" yaml:"header,omitempty"`
	Value     *string       `json:"value,omitzero" yaml:"value,omitempty"`
	Pointer   string        `json:"pointer,omitzero" yaml:"pointer,omitempty"`
	ValueJSON string        `json:"value_json,omitzero" yaml:"value_json,omitempty"`
	Service   string        `json:"service,omitzero" yaml:"service,omitempty"`
	Fault     string        `json:"fault,omitzero" yaml:"fault,omitempty"`
	Count     *int          `json:"count,omitzero" yaml:"count,omitempty"`
}

type SuiteRecord struct {
	Revision uint64 `json:"revision"`
	Suite    Suite  `json:"suite"`
}

type targetFile struct {
	Version int          `yaml:"version"`
	Targets []targetSpec `yaml:"targets"`
}
type targetSpec struct {
	ID      string `yaml:"id"`
	BaseURL string `yaml:"base_url"`
}

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,62}$`)
var requestPath = regexp.MustCompile(`^/[a-zA-Z0-9/._~-]*$`)
var headerName = regexp.MustCompile(`^[a-zA-Z0-9-]{1,64}$`)

func ValidID(id string) bool { return identifier.MatchString(id) }

func LoadTargets(path string) (map[string]url.URL, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open test target allowlist: %w", err)
	}
	defer file.Close()
	return ParseTargets(file)
}

func ParseTargets(r io.Reader) (map[string]url.URL, error) {
	var file targetFile
	if err := config.DecodeYAML(r, MaxDefinitionBytes, &file); err != nil {
		return nil, fmt.Errorf("%w: expected one YAML target allowlist with documented fields", ErrInvalid)
	}
	if file.Version != Version || len(file.Targets) < 1 || len(file.Targets) > 16 {
		return nil, fmt.Errorf("%w: target allowlist requires version 1 and 1 to 16 targets", ErrInvalid)
	}
	targets := make(map[string]url.URL, len(file.Targets))
	for i, entry := range file.Targets {
		if !ValidID(entry.ID) {
			return nil, fmt.Errorf("%w: targets[%d].id is invalid", ErrInvalid, i)
		}
		if _, exists := targets[entry.ID]; exists {
			return nil, fmt.Errorf("%w: targets[%d].id is duplicated", ErrInvalid, i)
		}
		address, err := security.Upstream(entry.BaseURL)
		if err != nil || len(entry.BaseURL) > 512 || (address.Path != "" && (!requestPath.MatchString(address.Path) || address.EscapedPath() != address.Path)) {
			return nil, fmt.Errorf("%w: targets[%d].base_url must be a fixed HTTP(S) URL with a safe base path and no credentials, query, or fragment", ErrInvalid, i)
		}
		targets[entry.ID] = *address
	}
	return targets, nil
}

func ParseSuite(r io.Reader) (Suite, error) {
	var suite Suite
	if err := config.DecodeYAML(r, MaxDefinitionBytes, &suite); err != nil {
		return Suite{}, fmt.Errorf("%w: expected one YAML suite with documented, unique fields", ErrInvalid)
	}
	return suite, suite.Validate()
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func (s Suite) Validate() error {
	if s.Version != Version || !ValidID(s.ID) || len(s.Tests) > MaxTests {
		return invalid("suite must have version 1, a valid id and at most %d tests", MaxTests)
	}
	seen := make(map[string]bool, len(s.Tests))
	for i, test := range s.Tests {
		if seen[test.ID] {
			return invalid("tests[%d].id is duplicated", i)
		}
		if err := test.validate(); err != nil {
			return invalid("tests[%d]: %s", i, err)
		}
		seen[test.ID] = true
	}
	body, err := json.Marshal(s, config.JSONOptions())
	if err != nil || len(body) > MaxDefinitionBytes {
		return invalid("suite must fit in %d bytes of UTF-8 JSON", MaxDefinitionBytes)
	}
	portable, err := yaml.Marshal(s)
	if err != nil || len(portable) > MaxDefinitionBytes {
		return invalid("suite must fit in %d bytes of portable YAML", MaxDefinitionBytes)
	}
	return nil
}

func (t Test) validate() error {
	if !ValidID(t.ID) || !ValidID(t.Target) {
		return errors.New("id and target must be lowercase identifiers")
	}
	if t.Timeout <= 0 || t.Timeout > time.Minute {
		return errors.New("timeout must be positive and at most 1m")
	}
	switch t.caseIntent() {
	case IntentApplicationOnly:
		if t.Scenario == "" {
			return t.validateDirectRequests()
		}
	case IntentLegacy, IntentVerified:
	default:
		return errors.New("intent must be legacy, application_only or verified")
	}
	if !ValidID(t.Scenario) {
		return errors.New("scenario must be a lowercase identifier")
	}
	if len(t.Steps) < 5 || len(t.Steps) > MaxSteps || t.Steps[0].Kind != "baseline" || t.Steps[len(t.Steps)-1].Kind != "verify" {
		return fmt.Errorf("steps must begin with baseline, end with verify and contain 5 to %d steps", MaxSteps)
	}
	stage, assertions := 0, 0
	for i, step := range t.Steps {
		if err := t.validateStep(step); err != nil {
			return fmt.Errorf("steps[%d]: %w", i, err)
		}
		assertions += len(step.Assertions)
		switch {
		case step.Kind == "baseline" && i == 0:
			stage = 1
		case step.Kind == "activate" && stage == 1:
			stage = 2
		case step.Kind == "request" && (stage == 2 || stage == 3):
			stage = 3
		case step.Kind == "deactivate" && stage == 3:
			stage = 4
		case step.Kind == "wait" && stage == 4:
		case step.Kind == "verify" && stage == 4 && i == len(t.Steps)-1:
			stage = 5
		default:
			return fmt.Errorf("steps[%d]: invalid step order", i)
		}
	}
	if assertions > MaxAssertions || stage != 5 {
		return fmt.Errorf("plan must use at most %d assertions and complete baseline, activation, request, deactivation and verification", MaxAssertions)
	}
	if t.Intent == IntentVerified {
		return t.validateVerifiedEvidence()
	}
	return nil
}

func (t Test) validateDirectRequests() error {
	if len(t.Steps) == 0 || len(t.Steps) > MaxSteps {
		return fmt.Errorf("application_only cases without a scenario require 1 to %d request steps", MaxSteps)
	}
	assertions := 0
	for i, step := range t.Steps {
		if step.Kind != "request" {
			return fmt.Errorf("steps[%d]: only request steps are allowed without a scenario", i)
		}
		if err := t.validateStep(step); err != nil {
			return fmt.Errorf("steps[%d]: %w", i, err)
		}
		assertions += len(step.Assertions)
	}
	if assertions > MaxAssertions {
		return fmt.Errorf("plan must use at most %d assertions", MaxAssertions)
	}
	return nil
}

func (t Test) validateStep(step Step) error {
	if err := step.validate(); err != nil {
		return err
	}
	if t.Intent == IntentApplicationOnly {
		for i, assertion := range step.Assertions {
			if !assertion.application() {
				return fmt.Errorf("assertions[%d]: application_only cases accept application assertions only", i)
			}
		}
	}
	return nil
}

func (t Test) validateVerifiedEvidence() error {
	pairedFault, recovery := false, false
	for i, step := range t.Steps {
		for j, assertion := range step.Assertions {
			switch assertion.Type {
			case "fault_injected", "fault_within":
				if step.Kind != "request" {
					return fmt.Errorf("steps[%d].assertions[%d]: verified fault assertions require an active request step", i, j)
				}
				if assertion.Type == "fault_injected" && slices.ContainsFunc(step.Assertions, Assertion.application) {
					pairedFault = true
				}
			case "recovered":
				recovery = true
			}
		}
	}
	if !pairedFault {
		return errors.New("verified cases require fault_injected and an application assertion in the same active request step")
	}
	if !recovery {
		return errors.New("verified cases require a recovered assertion in the final verify step")
	}
	return nil
}

func (s Step) validate() error {
	switch s.Kind {
	case "baseline", "request", "verify":
		if s.Wait != 0 || s.Timeout <= 0 || s.Timeout > 15*time.Second || s.ObserveFor < 0 || s.ObserveFor > 2*time.Second {
			return errors.New("request timeout must be positive and at most 15s, observe_for at most 2s")
		}
		if len(s.Path) > 256 || !requestPath.MatchString(s.Path) || !security.SafePath(s.Path, s.Path) {
			return errors.New("path must be canonical, absolute, and contain no query, fragment or escapes")
		}
		if s.Method != http.MethodGet && s.Method != http.MethodHead && s.Method != http.MethodPost {
			return errors.New("method must be GET, HEAD or POST")
		}
		if len(s.Assertions) == 0 || len(s.Assertions) > 8 {
			return errors.New("request steps require 1 to 8 assertions")
		}
		for i, assertion := range s.Assertions {
			if err := assertion.validate(s.Kind == "verify"); err != nil {
				return fmt.Errorf("assertions[%d]: %w", i, err)
			}
		}
		return nil
	case "activate", "deactivate":
		if s.Wait != 0 {
			return errors.New("activation steps do not accept a duration")
		}
	case "wait":
		if s.Wait <= 0 || s.Wait > 15*time.Second {
			return errors.New("wait duration must be positive and at most 15s")
		}
	default:
		return errors.New("unsupported step kind")
	}
	if s.Method != "" || s.Path != "" || s.Timeout != 0 || s.ObserveFor != 0 || len(s.Assertions) != 0 {
		return errors.New("only request steps accept HTTP or assertion fields")
	}
	return nil
}

func (a Assertion) application() bool {
	switch a.Type {
	case "status_equals", "status_in", "duration_below", "header_equals", "json_equals", "json_exists":
		return true
	default:
		return false
	}
}

func (a Assertion) validate(verify bool) error {
	valid := Assertion{Type: a.Type}
	ok := false
	switch a.Type {
	case "status_equals":
		valid.Status, ok = a.Status, validStatus(a.Status)
	case "status_in", "recovered":
		valid.Statuses = a.Statuses
		ok = len(a.Statuses) >= 1 && len(a.Statuses) <= 16 && (a.Type != "recovered" || verify)
		for _, code := range a.Statuses {
			ok = ok && validStatus(code)
		}
	case "duration_below":
		valid.Threshold, ok = a.Threshold, a.Threshold > 0 && a.Threshold <= 15*time.Second
	case "header_equals":
		valid.Header, valid.Value = a.Header, a.Value
		ok = headerName.MatchString(a.Header) && !sensitiveHeader(a.Header) && a.Value != nil && len(*a.Value) <= 256 && !strings.ContainsAny(*a.Value, "\r\n\x00")
	case "json_equals", "json_exists":
		valid.Pointer = a.Pointer
		ok = validPointer(a.Pointer)
		if a.Type == "json_equals" {
			valid.ValueJSON = a.ValueJSON
			scalar := jsontext.Value(a.ValueJSON)
			ok = ok && len(scalar) <= 256 && scalar.IsValid() && scalar.Kind() != '{' && scalar.Kind() != '['
		}
	case "fault_injected", "fault_within":
		valid.Service, valid.Fault = a.Service, a.Fault
		ok = ValidID(a.Service) && validFault(a.Fault)
		if a.Type == "fault_within" {
			valid.Threshold = a.Threshold
			ok = ok && a.Threshold > 0 && a.Threshold <= 15*time.Second
		}
	case "dependency_received", "upstream_error":
		valid.Service, ok = a.Service, ValidID(a.Service)
	case "requests_min", "requests_max":
		valid.Service, valid.Count = a.Service, a.Count
		ok = ValidID(a.Service) && a.Count != nil && *a.Count >= 0 && *a.Count <= 128
	}
	// Reject irrelevant options so a misspelled assertion never appears effective.
	if !ok || !sameAssertion(a, valid) {
		return errors.New("invalid assertion type, required fields or extra fields")
	}
	return nil
}

func sameAssertion(a, b Assertion) bool {
	return a.Status == b.Status && slices.Equal(a.Statuses, b.Statuses) && a.Threshold == b.Threshold &&
		a.Header == b.Header && a.Value == b.Value && a.Pointer == b.Pointer && a.ValueJSON == b.ValueJSON &&
		a.Service == b.Service && a.Fault == b.Fault && a.Count == b.Count
}

func validStatus(code int) bool { return code >= 200 && code <= 599 }

func validFault(name string) bool {
	switch faults.Type(name) {
	case faults.HTTPError, faults.Latency, faults.RateLimit, faults.ResponseReplacement, faults.MalformedJSON:
		return true
	}
	return false
}

func sensitiveHeader(name string) bool {
	switch strings.ToLower(name) {
	case "content-type", "cache-control", "retry-after", "x-test-mode":
		return false
	default:
		return true
	}
}

func validPointer(path string) bool {
	if len(path) == 0 || len(path) > 256 || path[0] != '/' || strings.Count(path, "/") > 16 {
		return false
	}
	for i := 0; i < len(path); i++ {
		if path[i] < ' ' || path[i] == 127 {
			return false
		}
		if path[i] == '~' && (i+1 == len(path) || (path[i+1] != '0' && path[i+1] != '1')) {
			return false
		}
	}
	return true
}
