package resilience

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/fdasabino/stresswire/internal/proxy"
)

const maxBody = 64 << 10
const maxEvidenceSamples = 8

func (r *Runner) httpStep(ctx context.Context, test *TestResult, snapshot *proxy.Snapshot, step Step, index int, faultsObserved map[string]bool) StepResult {
	result := StepResult{Index: index, Kind: step.Kind, State: Passed}
	scope, err := r.proxy.Observe(ctx, snapshot)
	if err != nil {
		result.State, result.Reason = ExecutionError, "observation_unavailable"
		return result
	}
	// The close owns cancellation of any outstanding scoped proxy requests.
	exchange, requestErr := r.request(ctx, test.Definition.Target, step, scope.Token())
	if requestErr == nil {
		requestErr = wait(ctx, step.ObserveFor)
	}
	exchange.events, exchange.gap = scope.Close()
	evaluation := assertions{exchange: exchange, faultPreviouslyObserved: faultsObserved}
	if requestErr != nil {
		result.Evidence = evaluation.evidence(step, nil, test.ScenarioService)
		switch {
		case errors.Is(requestErr, context.Canceled) || errors.Is(requestErr, context.DeadlineExceeded):
			result.State, result.Reason = stopped(requestErr)
		default:
			result.State, result.Reason = ExecutionError, "application_exchange_failed"
		}
		for i, assertion := range step.Assertions {
			result.Assertions = append(result.Assertions, AssertionResult{
				Index: i, Type: assertion.Type, State: Inconclusive, Reason: "application_exchange_incomplete",
			})
		}
		return result
	}
	if test.Intent == IntentVerified {
		evaluation.verifiedService = test.ScenarioService
	}
	for i, assertion := range step.Assertions {
		evaluated := evaluation.evaluate(i, assertion)
		result.State = mergeState(result.State, evaluated.State)
		result.Assertions = append(result.Assertions, evaluated)
		if evaluation.verifiedService != "" && step.Kind == "request" && assertion.Type == "fault_injected" && evaluated.State == Passed {
			faultsObserved[assertion.Service] = true
		}
	}
	if test.Intent == IntentLegacy && step.Kind == "request" && !exchange.gap.Incomplete() {
		for _, event := range exchange.events {
			if event.Request.Fault != "" {
				faultsObserved[event.Request.Service] = true
			}
		}
	}
	result.Evidence = evaluation.evidence(step, result.Assertions, test.ScenarioService)
	return result
}

func (r *Runner) request(parent context.Context, target string, step Step, capability string) (exchange, error) {
	address := r.targets[target]
	address.Path = strings.TrimSuffix(address.Path, "/") + step.Path
	address.RawPath = ""
	ctx, cancel := context.WithTimeout(parent, step.Timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, step.Method, address.String(), nil)
	if err != nil {
		return exchange{}, err
	}
	request.Header.Set(proxy.ContextHeader, capability)
	out := exchange{start: time.Now()}
	response, err := r.http.Do(request)
	if err != nil {
		return out, err
	}
	defer response.Body.Close()
	out.status, out.headers = response.StatusCode, response.Header
	out.body, err = io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	out.duration = time.Since(out.start)
	out.bodyLimited = len(out.body) > maxBody
	if out.bodyLimited {
		out.body = nil
	}
	return out, err
}

func (data assertions) evidence(step Step, results []AssertionResult, scenarioService string) *Evidence {
	evidence := &Evidence{Status: data.status, Duration: data.duration, Correlated: len(data.events)}
	if data.bodyLimited {
		evidence.Limitations = append(evidence.Limitations, "response_body_limit")
	}
	if data.gap.Incomplete() {
		evidence.Limitations = append(evidence.Limitations, "proxy_observation_gap")
	}
	if len(data.events) == 0 {
		evidence.Limitations = append(evidence.Limitations, "no_correlated_proxy_events")
	}
	data.diagnose(evidence, step, results, scenarioService)
	if len(data.events) > maxEvidenceSamples {
		evidence.MarkSamplesTruncated(true)
	}
	// Prefer a fault or genuine failure when there are more observations than
	// the report can retain. Assertion evaluation still uses the entire capture.
	for _, salient := range []bool{true, false} {
		for _, observation := range data.events {
			request := observation.Request
			if (request.Fault != "" || request.UpstreamError) != salient || len(evidence.Observations) == maxEvidenceSamples {
				continue
			}
			item := ProxyEvidence{
				RequestID: request.ID, Service: request.Service, Fault: request.Fault,
				Forwarded: request.Forwarded, UpstreamResponded: observation.UpstreamResponded,
				UpstreamError: request.UpstreamError, Outcome: request.Outcome,
			}
			if !observation.FaultAt.IsZero() {
				elapsed := observation.FaultAt.Sub(data.start)
				item.FaultAfter = &elapsed
			}
			evidence.Observations = append(evidence.Observations, item)
		}
	}
	return evidence
}
