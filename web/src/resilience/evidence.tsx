import { useState } from "react";
import type { Client, RequestEntry } from "../api";
import { Badge, Button, Card, faultNames, outcomeNames, utcDate } from "../ui";
import { isStatus, useRead } from "./data";
import type { CaseResult, RequestStep, Run, StepResult } from "./model";
import {
  active,
  applicationAssertion,
  assertionNames,
  captureSummary,
  caseIntents,
  diagnosticGroups,
  evidenceReason,
  expectation,
  isRequest,
  observation,
  passMeaning,
  phaseName,
  planProgress,
  runAPI,
} from "./model";
import { Problem, RunStatus, TestIntent } from "./view";

type Evidence = NonNullable<StepResult["evidence"]>;
type Sample = Evidence["observations"][number];
type Guidance = Run["diagnostic_guidance"];

function Diagnostics({
  test,
  guidance,
}: {
  test: CaseResult;
  guidance: Guidance;
}) {
  const groups = diagnosticGroups(test);
  if (!groups.size) return null;
  return (
    <ul className="case-diagnostics" aria-label="Dependency diagnostics">
      {Array.from(groups, ([code, facts]) => {
        const action = guidance?.find((help) => help.code === code)?.guidance;
        const recovery =
          code === "missing_fault_or_restored_dependency_evidence";
        const title =
          code === "no_correlated_service_requests"
            ? "No attributed dependency calls"
            : recovery
              ? "Recovery evidence is incomplete"
              : evidenceReason(code);
        return (
          <li key={code}>
            <strong>{title}</strong>
            {facts.map(({ index, item }) => (
              <div
                className="small"
                key={[index, item.expected_service, item.expected_fault].join(
                  ":",
                )}
              >
                Step {index + 1}
                {item.expected_service && (
                  <>
                    {" "}
                    · Expected <code>{item.expected_service}</code>
                  </>
                )}
                {item.expected_service_observations !== undefined && (
                  <> · {item.expected_service_observations} captured</>
                )}
                {item.observed_service && (
                  <>
                    {" "}
                    · Observed <code>{item.observed_service}</code>
                  </>
                )}
                {item.expected_fault && (
                  <>
                    {" "}
                    · Expected fault <code>{item.expected_fault}</code>
                  </>
                )}
                {item.observed_fault && (
                  <>
                    {" "}
                    · Observed fault <code>{item.observed_fault}</code>
                  </>
                )}
              </div>
            ))}
            {action &&
              (recovery ? (
                <details>
                  <summary>
                    Why a later response alone cannot prove recovery
                  </summary>
                  {action}
                </details>
              ) : (
                <div>{action}</div>
              ))}
          </li>
        );
      })}
    </ul>
  );
}

function SampleOutcome({ sample }: { sample: Sample }) {
  return (
    <span className="badges">
      <code>{sample.service || "Unrouted"}</code>
      {sample.fault && (
        <Badge tone="fault">
          {faultNames[sample.fault]}{" "}
          {sample.outcome === "injected" ? "injected" : "selected"}
        </Badge>
      )}
      {sample.outcome !== "forwarded" &&
        sample.outcome !== "injected" &&
        sample.outcome !== "upstream_error" && (
          <Badge>{outcomeNames[sample.outcome]}</Badge>
        )}
      <span>{sample.forwarded ? "Forwarded" : "Not forwarded"}</span>
      {sample.upstream_responded && <span>· Upstream responded</span>}
      {sample.forwarded && !sample.upstream_responded && (
        <span>· No upstream response recorded</span>
      )}
      {sample.upstream_error && (
        <Badge tone="error">Genuine upstream error</Badge>
      )}
    </span>
  );
}

function RequestSummary({
  step,
  result,
}: {
  step: RequestStep;
  result: StepResult;
}) {
  const { assertions, evidence } = result;
  const application = assertions.filter((item) =>
    applicationAssertion(item.type),
  );
  const statuses = assertions.filter((item) =>
    ["status_equals", "status_in", "recovered"].includes(item.type),
  );
  const status =
    statuses.find((item) => item.state === "failed") ?? statuses[0];
  const checks = assertions.filter(
    (item) =>
      !applicationAssertion(item.type) &&
      (item.state !== "passed" ||
        item.type === "recovered" ||
        item.type === "fault_injected" ||
        item.type === "fault_within"),
  );
  const response = evidence?.status ?? status?.observed_status;
  const sample = evidence?.observations[0];
  return (
    <>
      <span className="evidence-cell">
        <strong>
          Application{" "}
          {response !== undefined
            ? "· Observed HTTP " + response
            : "· No response recorded"}
        </strong>
        {status && (
          <span>Expected {expectation(step.assertions[status.index])}</span>
        )}
        {application.length > 0 && (
          <span className="small muted">
            {application.filter((check) => check.state === "passed").length} of{" "}
            {application.length} application{" "}
            {application.length === 1 ? "check" : "checks"} passed
          </span>
        )}
        {application
          .filter((item) => item.state !== "passed")
          .map((item) => (
            <span className="badges" key={item.index}>
              {assertionNames[item.type]} <RunStatus state={item.state} />
            </span>
          ))}
      </span>
      <span className="evidence-cell">
        {checks.map((item) => {
          const predicted = step.assertions[item.index];
          const fault = predicted && "fault" in predicted;
          const label =
            item.type === "recovered"
              ? "Dependency communication"
              : fault
                ? "Expected fault"
                : assertionNames[item.type];
          return (
            <span key={item.index} className="badges">
              <strong>{label}</strong>
              {fault
                ? faultNames[predicted.fault] +
                  " on " +
                  predicted.service +
                  ("threshold" in predicted
                    ? " within " + predicted.threshold
                    : "")
                : item.type !== "recovered" && expectation(predicted)}
              <RunStatus state={item.state} />
            </span>
          );
        })}
        {sample && (
          <span className="badges">
            {evidence.correlated > 1 && <span className="muted">Sample</span>}
            <SampleOutcome sample={sample} />
          </span>
        )}
        {evidence && (
          <span className="small muted">{captureSummary(evidence)}</span>
        )}
      </span>
    </>
  );
}

function RetainedTraffic({
  client,
  runID,
  id,
}: {
  client: Client;
  runID: number;
  id: number;
}) {
  const event = useRead<RequestEntry>(client, runAPI(runID) + "/traffic/" + id);
  if (event.loading) return <p role="status">Looking up retained traffic…</p>;
  if (isStatus(event.error, 404))
    return (
      <p role="status">
        Associated traffic is unavailable. The saved observation remains above.
      </p>
    );
  if (event.error)
    return (
      <Problem
        title="Could not look up retained traffic"
        error={event.error}
        retry={event.reload}
      />
    );
  const entry = event.value?.data;
  if (!entry) return null;
  return (
    <div className="inset">
      <strong>Retained traffic event #{entry.sequence}</strong>
      <div>
        <code>
          {entry.request.method} {entry.request.path}
        </code>{" "}
        ·{" "}
        {entry.request.status
          ? "HTTP " + entry.request.status
          : "No final HTTP status"}
      </div>
      <small>Recorded {utcDate(entry.at)} UTC</small>
    </div>
  );
}

function RecordedSample({
  sample,
  client,
  runID,
}: {
  sample: Sample;
  client: Client;
  runID: number;
}) {
  const [lookup, setLookup] = useState(false);
  return (
    <li>
      <span className="mono small muted">
        Request #{sample.request_id}
        {sample.fault_after && <> · Fault after {sample.fault_after}</>}
      </span>
      <SampleOutcome sample={sample} />
      <Button
        aria-expanded={lookup}
        aria-label={
          (lookup ? "Hide" : "Look up") +
          " traffic for request " +
          sample.request_id
        }
        onClick={() => setLookup((value) => !value)}
      >
        {lookup ? "Hide traffic" : "Look up traffic"}
      </Button>
      {lookup && (
        <RetainedTraffic client={client} runID={runID} id={sample.request_id} />
      )}
    </li>
  );
}

function RequestDetails({
  step,
  result,
  client,
  runID,
}: {
  step: RequestStep;
  result: StepResult;
  client: Client;
  runID: number;
}) {
  const evidence = result.evidence;
  const codes = new Set<string>(
    evidence?.diagnostics?.map((item) => item.code),
  );
  const covered = (reason: string) =>
    codes.has(reason) ||
    (reason === "no_correlated_proxy_events" &&
      codes.has("no_correlated_service_requests")) ||
    (reason === "no_correlated_service_requests" &&
      codes.has("unexpected_dependency_service")) ||
    (reason === "proxy_observation_gap" &&
      codes.has("incomplete_proxy_observation"));
  const limitations =
    evidence?.limitations.filter((limit) => !covered(limit)) ?? [];
  return (
    <div className="evidence-details">
      <section>
        <h3>Assertion results</h3>
        <ul>
          {result.assertions.map((item) => {
            const expected = expectation(step.assertions[item.index]);
            const observed = observation(item);
            return (
              <li key={item.index}>
                <div className="between">
                  <strong>{assertionNames[item.type]}</strong>
                  <RunStatus state={item.state} />
                </div>
                <div className="mono small muted">
                  {expected && <>Expected {expected}</>}
                  {expected && observed && " · "}
                  {observed && <>Observed {observed}</>}
                </div>
                {item.reason && !covered(item.reason) && (
                  <p>{evidenceReason(item.reason)}</p>
                )}
              </li>
            );
          })}
        </ul>
      </section>
      <section>
        <h3>Proxy observations</h3>
        {evidence && (
          <>
            <span className="small muted">{captureSummary(evidence)}</span>
            <ul>
              {evidence.observations.map((sample) => (
                <RecordedSample
                  key={sample.request_id}
                  sample={sample}
                  client={client}
                  runID={runID}
                />
              ))}
            </ul>
            {evidence.observations.some(
              (item) => item.fault === "rate_limit",
            ) && (
              <p>
                These observations cannot establish retry timing or backoff.
              </p>
            )}
            {limitations.length > 0 && (
              <ul
                className="resilience-limitations"
                aria-label="Evidence limitations"
              >
                {limitations.map((limit) => (
                  <li key={limit}>{evidenceReason(limit)}</li>
                ))}
              </ul>
            )}
          </>
        )}
        <p className="small">
          Step duration {result.duration} · Application duration{" "}
          {evidence?.duration ?? "unavailable"}
          {step.observe_for && <> · Observation window {step.observe_for}</>}
        </p>
      </section>
    </div>
  );
}

export function CaseEvidence({
  test,
  showOutcome,
  running,
  guidance,
  client,
  runID,
}: {
  test: CaseResult;
  showOutcome: boolean;
  running: boolean;
  guidance: Guidance;
  client: Client;
  runID: number;
}) {
  const { definition } = test;
  const progress = planProgress(test);
  const meaning = passMeaning(test);
  return (
    <Card className="case-evidence">
      <div className="between">
        <div className="actions">
          <h2>{definition.id}</h2>
          {showOutcome && (
            <>
              <RunStatus state={test.state} />
              <TestIntent>{caseIntents[test.intent ?? "legacy"]}</TestIntent>
            </>
          )}
        </div>
        <div className="actions muted">
          <span>
            Application <code>{definition.target}</code>
          </span>
          {definition.scenario && (
            <span>
              Scenario <code>{definition.scenario}</code>
            </span>
          )}
          {test.scenario_service && (
            <span>
              Dependency <code>{test.scenario_service}</code>
            </span>
          )}
        </div>
      </div>
      {meaning && <p>{meaning}</p>}
      <Diagnostics test={test} guidance={guidance} />
      <div className="between">
        <h3>Execution steps</h3>
        <span className="small muted">
          {progress.saved} of {progress.planned} steps saved
        </span>
      </div>
      <ol aria-label="Execution steps">
        {definition.steps.map((step, index) => {
          const result = test.steps.find((item) => item.index === index);
          const label = (
            <span className="phase-label">
              <strong>
                {index + 1}. {phaseName(definition, step)}
              </strong>
              {result ? (
                <RunStatus state={result.state} />
              ) : (
                <Badge>
                  {running && active(test.state)
                    ? index === progress.next
                      ? "Next to record"
                      : "Queued"
                    : "Not recorded"}
                </Badge>
              )}
            </span>
          );
          return (
            <li key={index}>
              {result && isRequest(step) ? (
                <details>
                  <summary>
                    {label}
                    <RequestSummary step={step} result={result} />
                  </summary>
                  <RequestDetails
                    step={step}
                    result={result}
                    client={client}
                    runID={runID}
                  />
                </details>
              ) : (
                <div className="control-step">
                  {label}
                  <span className="mono small muted">{result?.duration}</span>
                </div>
              )}
              {result?.reason && <p>{evidenceReason(result.reason)}</p>}
            </li>
          );
        })}
      </ol>
    </Card>
  );
}
