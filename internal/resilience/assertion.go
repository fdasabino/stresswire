package resilience

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fdasabino/stresswire/internal/faults"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

type exchange struct {
	status      int
	duration    time.Duration
	headers     http.Header
	body        []byte
	bodyLimited bool
	start       time.Time
	events      []proxy.Observation
	gap         proxy.ObservationGap
}

type assertions struct {
	exchange
	faultPreviouslyObserved map[string]bool
	verifiedService         string
}

func (data assertions) evaluate(index int, def Assertion) AssertionResult {
	result := AssertionResult{Index: index, Type: def.Type, State: Failed}
	switch def.Type {
	case "status_equals", "status_in":
		result.ObservedStatus = data.status
		if data.status == def.Status || slices.Contains(def.Statuses, data.status) {
			result.State = Passed
		}
	case "duration_below":
		if data.bodyLimited {
			result.State, result.Reason = Inconclusive, "response_body_limit"
			return result
		}
		result.ObservedTime = &data.duration
		if data.duration < def.Threshold {
			result.State = Passed
		}
	case "header_equals":
		headers := data.headers.Values(def.Header)
		if len(headers) == 1 && headers[0] == *def.Value {
			result.State = Passed
		}
	case "json_equals", "json_exists":
		if data.bodyLimited {
			result.State, result.Reason = Inconclusive, "response_body_limit"
			return result
		}
		root := jsontext.Value(data.body)
		if !root.IsValid() {
			result.Reason = "invalid_json_response"
			return result
		}
		field := jsonField(root, def.Pointer)
		if field != nil && (def.Type == "json_exists" || equalScalar(field, jsontext.Value(def.ValueJSON))) {
			result.State = Passed
		}
	case "recovered":
		result.ObservedStatus = data.status
		if data.verifiedService != "" {
			return data.verifiedRecovery(result, def)
		}
		if data.bodyLimited {
			result.State, result.Reason = Inconclusive, "response_body_limit"
			return result
		}
		if data.gap.Incomplete() || !slices.ContainsFunc(data.events, func(o proxy.Observation) bool {
			return o.UpstreamResponded && !o.Request.UpstreamError && data.faultPreviouslyObserved[o.Request.Service]
		}) {
			result.State, result.Reason = Inconclusive, "missing_fault_or_restored_dependency_evidence"
		} else if slices.Contains(def.Statuses, data.status) {
			result.State = Passed
		}
	default:
		return data.proxyAssertion(result, def)
	}
	return result
}

func (data assertions) verifiedRecovery(result AssertionResult, def Assertion) AssertionResult {
	if !slices.Contains(def.Statuses, data.status) {
		return result
	}
	if data.hasVerifiedRecoveryEvidence() {
		result.State = Passed
	} else {
		result.State, result.Reason = Inconclusive, "missing_fault_or_restored_dependency_evidence"
	}
	return result
}

func (data assertions) hasVerifiedRecoveryEvidence() bool {
	service := data.verifiedService
	return !data.gap.Incomplete() && data.faultPreviouslyObserved[service] && slices.ContainsFunc(data.events, func(o proxy.Observation) bool {
		request := o.Request
		return request.Service == service && request.Fault == "" && request.Forwarded && request.Outcome == telemetry.Forwarded &&
			o.UpstreamResponded && !request.UpstreamError
	})
}

func (data assertions) proxyAssertion(result AssertionResult, def Assertion) AssertionResult {
	if data.gap.Incomplete() {
		result.State, result.Reason = Inconclusive, "incomplete_proxy_observation"
		return result
	}
	count := 0
	confirmed, reachedFaultDecision, expectedFaultInterrupted := false, false, false
	for _, event := range data.events {
		request := event.Request
		if request.Service != def.Service {
			continue
		}
		count++
		switch def.Type {
		case "dependency_received":
			confirmed = confirmed || event.UpstreamResponded
		case "upstream_error":
			confirmed = confirmed || request.UpstreamError
		case "fault_injected":
			reachedFaultDecision = reachedFaultDecision || request.Forwarded || request.Fault != ""
			if string(request.Fault) == def.Fault {
				if data.verifiedService == "" || request.Fault == faults.Latency || request.Outcome == telemetry.Injected {
					confirmed = true
				} else {
					expectedFaultInterrupted = true
				}
			}
		case "fault_within":
			if string(request.Fault) == def.Fault && !event.FaultAt.Before(data.start) && event.FaultAt.Sub(data.start) <= def.Threshold {
				confirmed = true
				delay := event.FaultAt.Sub(data.start)
				if result.ObservedTime == nil || delay < *result.ObservedTime {
					result.ObservedTime = &delay
				}
			}
		}
	}
	if count == 0 {
		result.State, result.Reason = Inconclusive, "no_correlated_service_requests"
		return result
	}
	result.ObservedCount = &count
	switch def.Type {
	case "requests_min":
		confirmed = count >= *def.Count
	case "requests_max":
		confirmed = count <= *def.Count
	}
	if confirmed {
		result.State = Passed
	} else if data.verifiedService != "" && def.Type == "fault_injected" {
		if reachedFaultDecision && !expectedFaultInterrupted {
			result.Reason = "expected_fault_not_observed"
		} else {
			result.State, result.Reason = Inconclusive, "insufficient_fault_evidence"
		}
	}
	return result
}

func jsonField(value jsontext.Value, pointer string) jsontext.Value {
	for name := range strings.SplitSeq(pointer[1:], "/") {
		name = strings.ReplaceAll(strings.ReplaceAll(name, "~1", "/"), "~0", "~")
		switch value.Kind() {
		case '{':
			var object map[string]jsontext.Value
			if json.Unmarshal(value, &object) != nil {
				return nil
			}
			value = object[name]
		case '[':
			var array []jsontext.Value
			index, err := strconv.Atoi(name)
			if err != nil || index < 0 || strconv.Itoa(index) != name || json.Unmarshal(value, &array) != nil || index >= len(array) {
				return nil
			}
			value = array[index]
		default:
			return nil
		}
	}
	return value
}

func equalScalar(observed, expected jsontext.Value) bool {
	if observed.Kind() != expected.Kind() {
		return false
	}
	if expected.Kind() == '"' {
		var left, right string
		return json.Unmarshal(observed, &left) == nil && json.Unmarshal(expected, &right) == nil && left == right
	}
	return bytes.Equal(bytes.TrimSpace(observed), bytes.TrimSpace(expected))
}
