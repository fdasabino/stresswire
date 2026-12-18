import type { Scenario } from "../api";
import type { components } from "../api-schema";
import { durationMs } from "../duration.ts";

type Schema = components["schemas"];
export type Suite = Schema["TestSuite"];
export type SuiteRecord = Schema["SuiteRecord"];
export type TestCase = Schema["ResilienceTest"];
export type Step = Schema["TestStep"];
export type RequestStep = Extract<Step, { method: string }>;
export type Assertion = Schema["TestAssertion"];
export type Run = Schema["TestRun"];
export type RunSummary = Schema["TestRunSummary"];
export type State = Schema["TestRunState"];
export type CaseResult = Schema["TestCaseResult"];
export type StepResult = Schema["TestStepResult"];
export type AssertionResult = Schema["TestAssertionResult"];
export type RunPage = { items: RunSummary[]; next_before?: number };

export const identifiers = /^[a-z][a-z0-9_-]{0,62}$/;
export const identifierPattern = "[a-z][a-z0-9_\\-]{0,62}";
export const maxDefinitionBytes = 32 * 1024;
export const root = "/resilience";
export const suiteRoute = (id: string) =>
  root + "/suites/" + encodeURIComponent(id);
export const caseRoute = (suite: string, id: string) =>
  suiteRoute(suite) + "/tests/" + encodeURIComponent(id);
export const runRoute = (run: number) => root + "/runs/" + run;
export const suiteAPI = (id: string) =>
  "/test-suites/" + encodeURIComponent(id);
export const caseAPI = (suite: string, id: string) =>
  suiteAPI(suite) + "/tests/" + encodeURIComponent(id);
export const runAPI = (run: number) => "/test-runs/" + run;
export const runHistoryAPI = (limit: number, before?: number) =>
  "/test-runs?view=summary&limit=" +
  limit +
  (before ? "&before=" + before : "");

export const states: Record<State, { label: string; tone: string }> = {
  queued: { label: "Queued", tone: "neutral" },
  running: { label: "Running", tone: "active" },
  passed: { label: "Passed", tone: "active" },
  failed: { label: "Failed", tone: "error" },
  inconclusive: { label: "Inconclusive", tone: "warning" },
  cancelled: { label: "Cancelled", tone: "neutral" },
  timed_out: { label: "Timed out", tone: "warning" },
  execution_error: { label: "Execution error", tone: "error" },
};

export function active(state: State) {
  return state === "queued" || state === "running";
}

export function canDownload(run: Run) {
  return !active(run.state) && run.cleanup !== "recovery_required";
}

export const stepNames: Record<Step["kind"], string> = {
  baseline: "Baseline",
  activate: "Activate fault",
  request: "Request under fault",
  deactivate: "Deactivate fault",
  wait: "Recovery wait",
  verify: "Verify recovery",
};

export const assertionNames: Record<Assertion["type"], string> = {
  status_equals: "Application status equals",
  status_in: "Application status in allowed set",
  duration_below: "Application duration below",
  header_equals: "Response header equals",
  json_exists: "JSON field exists",
  json_equals: "JSON field equals",
  recovered: "Dependency communication",
  fault_injected: "Expected fault injected",
  fault_within: "Fault within interval",
  dependency_received: "Dependency received request",
  upstream_error: "Genuine upstream error",
  requests_min: "Minimum attributed requests",
  requests_max: "Maximum attributed requests",
};

export const allowedHeaders = [
  "Content-Type",
  "Cache-Control",
  "Retry-After",
  "X-Test-Mode",
];

export const caseIntents: Record<Schema["ResilienceCaseIntent"], string> = {
  legacy: "Legacy",
  application_only: "Application only",
  verified: "Fault and response checks",
};

export function directApplicationCase(test: TestCase) {
  return test.intent === "application_only" && !test.scenario;
}

export function applicationAssertion(type: string) {
  return [
    "status_equals",
    "status_in",
    "duration_below",
    "header_equals",
    "json_equals",
    "json_exists",
  ].includes(type);
}

export function isRequest(step: Step): step is RequestStep {
  return "assertions" in step;
}

export function newRequest(kind: RequestStep["kind"]): RequestStep {
  return {
    kind,
    method: "GET",
    path: "/",
    timeout: "2s",
    assertions: [{ type: "status_equals", status: NaN }],
  };
}

export function draftCase(
  intent: "verified" | "application_only",
  target = "",
  scenario?: Scenario,
): TestCase {
  const request = newRequest("request");
  const test: TestCase = {
    id: "",
    intent,
    target,
    timeout: "8s",
    steps: [request],
  };
  if (intent === "application_only" && !scenario) return test;
  const baseline = newRequest("baseline");
  const verify = newRequest("verify");
  if (intent === "verified") {
    const service = scenario?.service ?? "";
    baseline.assertions.push({ type: "dependency_received", service });
    request.assertions.push({
      type: "fault_injected",
      service,
      fault: scenario?.rules[0].fault.type ?? "http_error",
    });
    verify.assertions = [{ type: "recovered", statuses: [] }];
  }
  return {
    ...test,
    scenario: scenario?.name,
    steps: [
      baseline,
      { kind: "activate" },
      request,
      { kind: "deactivate" },
      verify,
    ],
  };
}

// Only offer the bundled E4 expectations for the matching example configuration.
// The operator still has to confirm that the target implements the example.
export function bankingRecipe(target: string, scenario?: Scenario) {
  if (
    target !== "account-application" ||
    scenario?.service !== "bank" ||
    scenario.rules.length !== 1
  )
    return;
  const { match, fault } = scenario.rules[0];
  if (
    match?.method !== "GET" ||
    match.path !== "/balance" ||
    (fault.probability ?? 1) !== 1
  )
    return;
  if (fault.type === "http_error" && fault.status === 503) return "unavailable";
  if (fault.type === "latency" && durationMs(fault.duration) === 2000)
    return "deadline";
  if (fault.type === "rate_limit" && fault.retry_after === 7)
    return "rate_limited";
}

export function recipeSteps(target: string, scenario: Scenario): Step[] {
  const reason = bankingRecipe(target, scenario);
  if (!reason)
    throw new Error("Select the banking fixture and a matching scenario.");
  const json = (pointer: string, value: string | number): Assertion => ({
    type: "json_equals",
    pointer,
    value_json: JSON.stringify(value),
  });
  const get = (
    kind: RequestStep["kind"],
    assertions: Assertion[],
    observe_for = "50ms",
  ): RequestStep => ({
    kind,
    method: "GET",
    path: "/snapshot",
    timeout: "2s",
    observe_for,
    assertions,
  });
  return [
    get("baseline", [
      { type: "status_equals", status: 200 },
      { type: "dependency_received", service: "bank" },
      json("/mode", "live"),
      json("/balance", 42),
    ]),
    { kind: "activate" },
    get(
      "request",
      [
        { type: "status_equals", status: 200 },
        json("/mode", "fallback"),
        json("/balance", 40),
        json("/reason", reason),
        ...(reason === "rate_limited" ? [json("/retry_after", 7)] : []),
        {
          type: "fault_injected",
          service: "bank",
          fault: scenario.rules[0].fault.type,
        },
        { type: "requests_min", service: "bank", count: 1 },
        { type: "requests_max", service: "bank", count: 1 },
      ],
      reason === "deadline" ? "300ms" : "100ms",
    ),
    { kind: "deactivate" },
    get("verify", [
      { type: "recovered", statuses: [200] },
      json("/mode", "live"),
      json("/balance", 42),
    ]),
  ];
}

export const assertionGroups = [
  "Application behaviour",
  "Intended fault evidence",
  "Dependency observations",
  "Recovery evidence",
] as const;

export function purpose(
  type: Assertion["type"],
): (typeof assertionGroups)[number] {
  if (applicationAssertion(type)) return "Application behaviour";
  if (type === "recovered") return "Recovery evidence";
  if (type === "fault_injected" || type === "fault_within")
    return "Intended fault evidence";
  return "Dependency observations";
}

export function phaseName(test: TestCase, step: Step) {
  return directApplicationCase(test) && step.kind === "request"
    ? "Application request"
    : stepNames[step.kind];
}

export function newAssertion(
  type: Assertion["type"],
  service: string,
): Assertion {
  switch (type) {
    case "status_equals":
      return { type, status: NaN };
    case "status_in":
    case "recovered":
      return { type, statuses: [] };
    case "duration_below":
      return { type, threshold: "1s" };
    case "header_equals":
      return { type, header: allowedHeaders[0], value: "" };
    case "json_exists":
      return { type, pointer: "/" };
    case "json_equals":
      return { type, pointer: "/", value_json: "null" };
    case "fault_injected":
      return { type, service, fault: "http_error" };
    case "fault_within":
      return { type, service, fault: "http_error", threshold: "1s" };
    case "dependency_received":
    case "upstream_error":
      return { type, service };
    case "requests_min":
    case "requests_max":
      return { type, service, count: 1 };
  }
}

function durationIn(value: string, maxMs: number, allowZero = false) {
  const ms = durationMs(value);
  return (allowZero ? ms >= 0 : ms > 0) && ms <= maxMs;
}

function statusCode(status: number) {
  return Number.isInteger(status) && status >= 200 && status <= 599;
}

export function parseScalar(
  value: string,
): string | number | boolean | null | undefined {
  try {
    const scalar: unknown = JSON.parse(value);
    if (
      scalar === null ||
      typeof scalar === "string" ||
      typeof scalar === "number" ||
      typeof scalar === "boolean"
    ) {
      return scalar;
    }
  } catch {
    // Invalid text stays in the draft and is reported by the editor.
  }
}

export function assertionProblem(
  assertion: Assertion,
  step: RequestStep,
  services: string[],
) {
  if ("service" in assertion && !services.includes(assertion.service))
    return "Select a configured dependency service.";
  if ("status" in assertion && !statusCode(assertion.status))
    return "Enter an HTTP status between 200 and 599.";
  if (
    "statuses" in assertion &&
    (assertion.statuses.length === 0 ||
      assertion.statuses.length > 16 ||
      !assertion.statuses.every(statusCode))
  ) {
    return "Enter allowed HTTP statuses between 200 and 599, separated by commas.";
  }
  if ("threshold" in assertion && !durationIn(assertion.threshold, 15000))
    return "Enter a positive duration up to 15s.";
  if (
    "count" in assertion &&
    (!Number.isInteger(assertion.count) ||
      assertion.count < 0 ||
      assertion.count > 128)
  ) {
    return "Enter a request count from 0 to 128.";
  }
  if (
    "pointer" in assertion &&
    !/^\/(?:[^~\u0000-\u001f]|~[01])*$/.test(assertion.pointer)
  )
    return "Enter a JSON pointer starting with /.";
  if (
    assertion.type === "json_equals" &&
    parseScalar(assertion.value_json) === undefined
  ) {
    return "Enter one JSON scalar. Put double quotes around strings.";
  }
  if (assertion.type === "recovered" && step.kind !== "verify")
    return "Use recovery assertions in the final verification step.";
  return "";
}

export function caseProblem(
  value: TestCase,
  targets: string[],
  scenarios: string[],
  services: string[],
) {
  if (!identifiers.test(value.id))
    return {
      message:
        "Enter a test ID starting with a lowercase letter, using up to 63 letters, digits, hyphens or underscores.",
    };
  if (!targets.includes(value.target))
    return { message: "Select an application from the startup allowlist." };
  if (
    !directApplicationCase(value) &&
    !scenarios.includes(value.scenario ?? "")
  )
    return { message: "Select a saved dependency scenario." };
  if (!durationIn(value.timeout, 60000))
    return { message: "Enter a positive test timeout up to 1m." };
  const total = value.steps.reduce(
    (n, step) => n + (isRequest(step) ? step.assertions.length : 0),
    0,
  );
  if (total > 32) return { message: "A test can contain up to 32 assertions." };
  for (const [stepIndex, step] of value.steps.entries()) {
    if (directApplicationCase(value) && step.kind !== "request")
      return {
        stepIndex,
        message: "Use request steps in a case without a scenario.",
      };
    if (step.kind === "wait" && !durationIn(step.duration, 15000))
      return { stepIndex, message: "Enter a positive wait up to 15s." };
    if (!isRequest(step)) continue;
    if (
      !/^\/[a-zA-Z0-9/._~-]*$/.test(step.path) ||
      step.path.length > 256 ||
      step.path.includes("//") ||
      step.path.split("/").some((part) => part === "." || part === "..")
    ) {
      return {
        stepIndex,
        message:
          "Enter a canonical application path starting with /. Omit query parameters and fragments.",
      };
    }
    if (!durationIn(step.timeout, 15000))
      return {
        stepIndex,
        message: "Enter a positive request timeout up to 15s.",
      };
    if (step.observe_for && !durationIn(step.observe_for, 2000, true))
      return {
        stepIndex,
        message: "Enter an observation duration from 0 to 2s.",
      };
    if (step.assertions.length === 0)
      return {
        stepIndex,
        message: "Add at least one assertion to this request.",
      };
    for (const [assertionIndex, assertion] of step.assertions.entries()) {
      if (
        value.intent === "application_only" &&
        !applicationAssertion(assertion.type)
      ) {
        return {
          stepIndex,
          assertionIndex,
          message: "Use an application assertion in an application-only case.",
        };
      }
      const message = assertionProblem(assertion, step, services);
      if (message) return { stepIndex, assertionIndex, message };
    }
  }
}

export function move<T>(items: T[], from: number, to: number) {
  if (
    from < 0 ||
    from >= items.length ||
    to < 0 ||
    to >= items.length ||
    from === to
  )
    return items;
  const next = [...items];
  next.splice(to, 0, ...next.splice(from, 1));
  return next;
}

export function summarizeAssertions(tests: CaseResult[]) {
  const counts = { passed: 0, failed: 0, inconclusive: 0 };
  for (const test of tests) {
    for (const step of test.steps) {
      for (const assertion of step.assertions) counts[assertion.state]++;
    }
  }
  return counts;
}

export function planProgress(test: CaseResult) {
  const recorded = new Set(test.steps.map((step) => step.index));
  const next = test.definition.steps.findIndex(
    (_, index) => !recorded.has(index),
  );
  return {
    saved: recorded.size,
    planned: test.definition.steps.length,
    next: active(test.state) && next >= 0 ? next : null,
  };
}

export function expectation(assertion?: Assertion) {
  if (!assertion) return "";
  switch (assertion.type) {
    case "status_equals":
      return "HTTP " + assertion.status;
    case "status_in":
    case "recovered":
      return "HTTP " + assertion.statuses.join(", ");
    case "duration_below":
      return "Below " + assertion.threshold;
    case "header_equals":
      return assertion.header + " matches authored value";
    case "json_exists":
      return assertion.pointer + " exists";
    case "json_equals": {
      const scalar = parseScalar(assertion.value_json);
      return (
        assertion.pointer +
        " = " +
        (typeof scalar === "string" || scalar === undefined
          ? "authored scalar"
          : assertion.value_json)
      );
    }
    case "fault_injected":
      return assertion.fault.replaceAll("_", " ") + " on " + assertion.service;
    case "fault_within":
      return (
        assertion.fault.replaceAll("_", " ") +
        " on " +
        assertion.service +
        " within " +
        assertion.threshold
      );
    case "dependency_received":
    case "upstream_error":
      return assertion.service;
    case "requests_min":
      return assertion.service + " ≥ " + assertion.count;
    case "requests_max":
      return assertion.service + " ≤ " + assertion.count;
  }
}

export function observation(value: AssertionResult) {
  if (value.observed_status !== undefined)
    return "HTTP " + value.observed_status;
  if (value.observed_duration !== undefined) return value.observed_duration;
  if (value.observed_count !== undefined)
    return value.observed_count + " attributed";
}

export const evidenceReasons: Record<string, string> = {
  application_exchange_failed: "The application exchange failed.",
  application_exchange_incomplete: "The application exchange did not complete.",
  assertion_failed: "One or more assertions failed.",
  cancelled: "Cancellation stopped the run.",
  deadline_exceeded: "The execution deadline was reached.",
  expected_fault_not_observed:
    "The intended dependency was exercised without the expected fault.",
  incomplete_proxy_observation: "The proxy observation window was incomplete.",
  insufficient_evidence:
    "The runner could not establish the required evidence.",
  insufficient_fault_evidence:
    "Attributed requests did not establish whether the expected fault was applied.",
  invalid_json_response: "The application response was not valid JSON.",
  missing_fault_or_restored_dependency_evidence:
    "Check for an observed fault and a later fault-free response from the same dependency.",
  no_correlated_proxy_events: "No attributed dependency calls were captured.",
  no_correlated_service_requests:
    "No attributed calls for the selected dependency were captured.",
  unexpected_dependency_service:
    "A different configured dependency was observed.",
  observation_overflow: "The private capture limit was exceeded.",
  pending_dependency_completions:
    "Dependency calls were still pending when the window closed.",
  observation_unavailable: "The proxy observation scope was unavailable.",
  process_interrupted: "Stresswire stopped before it could finish this run.",
  progress_write_failed: "Step progress could not be saved.",
  proxy_observation_gap: "The private observation window was incomplete.",
  report_observation_samples_truncated:
    "Only a bounded sample of attributed requests is shown.",
  report_size_limit:
    "The report exceeded the storage limit. Step results may be missing.",
  response_body_limit:
    "The application response exceeded the inspection limit.",
  running_state_write_failed: "The runner could not save the running state.",
  terminal_state_write_failed_restart_required:
    "The final state could not be saved. Restart Stresswire to reconcile the record.",
};

export function evidenceReason(value: string) {
  return evidenceReasons[value] ?? value.replaceAll("_", " ");
}

export function downloadReady(
  contentType: string | null,
  kind: "json" | "yaml" | "xml",
) {
  return contentType?.split(";")[0].trim() === "application/" + kind;
}

// The saved suite can change after execution. Only the recorded case intent
// establishes what a pass means, including for reports predating intent.
export function intentSummary(cases: Pick<CaseResult, "intent">[]) {
  return summarizeIntents(cases.map((item) => item.intent ?? "legacy"));
}

export function summarizeIntents(intents: Schema["ResilienceCaseIntent"][]) {
  const labels = new Set(intents.map((item) => caseIntents[item]));
  if (labels.size > 1) return "Mixed intents";
  return [...labels][0] ?? "Intent unavailable";
}

export function passMeaning(test: CaseResult) {
  if (test.state !== "passed") return;
  switch (test.intent) {
    case "verified":
      return "The configured checks passed and the same dependency responded after the fault. Even a 404 can qualify. Check application assertions for business recovery.";
    case "application_only":
      return "Only application behaviour was checked.";
    default:
      return "Legacy checks passed. Verified resilience was not established.";
  }
}

type Diagnostic = Schema["TestObservationDiagnostic"];

export function captureSummary({
  correlated,
  observations,
  capture,
}: Schema["TestEvidence"]) {
  const count = observations.length;
  const samples = count + (count === 1 ? " sample" : " samples");
  const gap = capture
    ? " · " +
      (capture.overflow ?? 0) +
      " over limit · " +
      (capture.pending ?? 0) +
      " pending at close"
    : "";
  return correlated + " captured · " + samples + gap;
}

// Group troubleshooting advice once per diagnostic code. Keep the facts from
// each affected step, and never infer an incident from the help catalogue.
export function diagnosticGroups(test: CaseResult) {
  const groups = new Map<
    Diagnostic["code"],
    { index: number; item: Diagnostic }[]
  >();
  for (const step of test.steps) {
    for (const item of step.evidence?.diagnostics ?? []) {
      const facts = groups.get(item.code) ?? [];
      facts.push({ index: step.index, item });
      groups.set(item.code, facts);
    }
  }
  return groups;
}
