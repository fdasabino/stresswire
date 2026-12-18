import type { Client, Rule, Scenario } from "../api";
import { Badge, faultSummary } from "../ui";
import { yamlRequest } from "./data";
import type { Assertion, TestCase } from "./model";
import {
  assertionNames,
  caseIntents,
  expectation,
  isRequest,
  phaseName,
  purpose,
} from "./model";

// JSON flow syntax is valid YAML. Use the same non-writing parser, reference
// checks and evidence validation as YAML transfer, before showing confirmation.
export async function validatePlan(
  client: Client,
  id: string,
  tests: TestCase[],
) {
  const { data } = await client.data<{ valid: true }>(
    "/test-definitions/validate",
    yamlRequest(JSON.stringify({ version: 1, id, tests })),
  );
  if (!data.valid) throw new Error("Validation unavailable");
}

function RuleLine({ rule: { match, fault } }: { rule: Rule }) {
  return (
    <li>
      <code>
        {match?.method || "Any method"} {match?.path || "any path"}
      </code>
      {" → "}
      {faultSummary(fault)}
      {fault.type === "rate_limit" &&
        " · HTTP 429 · Retry-After " + (fault.retry_after ?? 1) + "s"}
      {" · "}
      {Number(((fault.probability ?? 1) * 100).toPrecision(15))}%
    </li>
  );
}

export function MatchPreview({ scenario }: { scenario: Scenario }) {
  return (
    <div className="inset match-preview">
      <strong>
        {scenario.service} · {scenario.name}
      </strong>
      <ol>
        <RuleLine rule={scenario.rules[0]} />
      </ol>
      {scenario.rules.length > 1 && (
        <details>
          <summary>Show remaining rules ({scenario.rules.length - 1})</summary>
          <ol start={2}>
            {scenario.rules.slice(1).map((rule, i) => (
              <RuleLine key={i} rule={rule} />
            ))}
          </ol>
        </details>
      )}
      <p>
        First exact match on the service-relative path wins. A probability miss
        forwards without trying later rules.
      </p>
      {scenario.rules.some((rule) => rule.fault.type === "rate_limit") && (
        <p>
          Rate limiting can test a fallback or parsed hint. Retry timing and
          backoff remain unproven.
        </p>
      )}
    </div>
  );
}

export function authoredExpectation(assertion: Assertion) {
  if (assertion.type === "json_equals")
    return assertion.pointer + " = " + assertion.value_json;
  if (assertion.type === "header_equals")
    return assertion.header + " = " + JSON.stringify(assertion.value);
  if (assertion.type === "status_equals" && !Number.isFinite(assertion.status))
    return "Enter expected status";
  if ("statuses" in assertion && !assertion.statuses.every(Number.isFinite))
    return "Check status codes";
  if ("statuses" in assertion && !assertion.statuses.length)
    return "Enter allowed statuses";
  return expectation(assertion);
}

export function Experiment({
  test,
  scenarios,
}: {
  test: TestCase;
  scenarios: Scenario[];
}) {
  const scenario = scenarios.find((item) => item.name === test.scenario);
  return (
    <section className="experiment stack-sm">
      <div className="between">
        <h3>
          {test.id} · {test.target}
        </h3>
        <Badge>{caseIntents[test.intent ?? "legacy"]}</Badge>
      </div>
      {scenario ? (
        <MatchPreview scenario={scenario} />
      ) : (
        <p>
          {test.scenario
            ? "Missing scenario " + test.scenario
            : "Direct application requests without a scenario."}
        </p>
      )}
      {test.steps.map((step, index) => {
        if (step.kind === "wait")
          return <p key={index}>Wait {step.duration} before recovery.</p>;
        if (!isRequest(step)) return null;
        return (
          <div key={index}>
            <strong>{phaseName(test, step)}</strong> ·{" "}
            <code>
              {step.method} {step.path}
            </code>
            <dl>
              {Array.from(
                new Set(step.assertions.map((item) => purpose(item.type))),
              ).map((group) => (
                <div key={group}>
                  <dt>{group}</dt>
                  <dd>
                    {step.assertions
                      .filter((item) => purpose(item.type) === group)
                      .map((item) => {
                        const value = authoredExpectation(item);
                        return [
                          "status_equals",
                          "header_equals",
                          "json_equals",
                          "fault_injected",
                          "recovered",
                        ].includes(item.type)
                          ? value
                          : assertionNames[item.type] + " · " + value;
                      })
                      .join(" · ")}
                  </dd>
                </div>
              ))}
            </dl>
          </div>
        );
      })}
      <p>
        {test.intent === "verified"
          ? "After the expected fault, check the application status and a fault-free response from the same dependency. A 3xx or 4xx can qualify. Use application assertions to check business behaviour."
          : test.intent === "application_only"
            ? "Only application checks count. A pass cannot establish fault injection or recovery."
            : "Legacy rules apply. Only the listed assertions are required."}
      </p>
    </section>
  );
}

export function Outcomes() {
  return (
    <div className="outcomes">
      <p>
        <strong>Pass</strong> when all required checks pass.{" "}
        <strong>Fail</strong> on a contradicted assertion, including a verified
        fault absent from complete evidence. <strong>Inconclusive</strong> when
        required evidence is missing and no assertion failed.
      </p>
      <p>
        Runs send real requests. Scenario activation is private to the run. Live
        settings stay unchanged.
      </p>
    </div>
  );
}
