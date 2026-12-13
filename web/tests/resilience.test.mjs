import test from "node:test";
import assert from "node:assert/strict";
import {
  active, canDownload, caseProblem, draftCase, downloadReady, expectation, move, newAssertion,
  observation, planProgress, states, summarizeAssertions,
} from "../src/resilience/model.ts";

test("application and proxy expectations follow their schema and author privacy", () => {
  assert.equal(expectation({ type: "status_equals", status: 503 }), "HTTP 503");
  assert.equal(observation({ observed_status: 200 }), "HTTP 200");
  assert.equal(observation({ observed_count: 0 }), "0 attributed");
  assert.equal(expectation({ type: "json_equals", pointer: "/mode", value_json: '"synthetic-marker"' }), "/mode = authored scalar");
  assert.equal(expectation({ type: "header_equals", header: "X-Test-Mode", value: "private-marker" }),
    "X-Test-Mode matches authored value");
  assert.deepEqual(newAssertion("fault_within", "bank"), {
    type: "fault_within", service: "bank", fault: "http_error", threshold: "1s",
  });
});

test("phase order, typed assertions and context errors stay explicit", () => {
  const draft = { ...draftCase("local-app", "banking-outage"), id: "sample" };
  assert.deepEqual(draft.steps.map(step => step.kind), ["baseline", "activate", "request", "deactivate", "verify"]);
  assert.equal(caseProblem(draft, ["local-app"], ["banking-outage"], ["bank"]), undefined);
  assert.match(caseProblem(draft, [], ["banking-outage"], ["bank"]).message, /allowlist/);
  const request = draft.steps[2];
  request.path = "/balance?secret=marker";
  assert.equal(caseProblem(draft, ["local-app"], ["banking-outage"], ["bank"]).stepIndex, 2);
  request.path = "/balance";
  request.assertions[0] = { type: "json_equals", pointer: "/mode", value_json: "[1]" };
  assert.equal(caseProblem(draft, ["local-app"], ["banking-outage"], ["bank"]).assertionIndex, 0);
  assert.deepEqual(move(["a", "b", "c"], 1, 0), ["b", "a", "c"]);
});

test("application-only cases are editable without a dependency scenario", () => {
  const direct = {
    ...draftCase("local-app"), id: "sample", intent: "application_only",
    steps: [{ kind: "request", method: "GET", path: "/", timeout: "1s", assertions: [{ type: "status_equals", status: 200 }] }],
  };
  assert.equal(caseProblem(direct, ["local-app"], [], []), undefined);
  assert.match(caseProblem({ ...direct, intent: undefined }, ["local-app"], [], []).message, /scenario/);
  direct.steps[0].assertions[0] = newAssertion("fault_injected", "bank");
  assert.match(caseProblem(direct, ["local-app"], [], ["bank"]).message, /application assertion/);
});

test("progress uses persisted steps and treats report readiness separately", () => {
  const example = {
    state: "running",
    definition: draftCase(),
    steps: [{ index: 0, assertions: [{ state: "passed" }] }, { index: 2, assertions: [{ state: "inconclusive" }] }],
  };
  assert.deepEqual(planProgress(example), { saved: 2, planned: 5, next: 1 });
  assert.equal(planProgress({ ...example, state: "cancelled" }).next, null);
  assert.deepEqual(summarizeAssertions([example]), { passed: 1, failed: 0, inconclusive: 1 });
  assert.equal(states.execution_error.label, "Execution error");
  assert.equal(active("timed_out"), false);
  assert.equal(canDownload({ state: "running", cleanup: "pending" }), false);
  assert.equal(canDownload({ state: "execution_error", cleanup: "recovery_required" }), false);
  assert.equal(canDownload({ state: "inconclusive", cleanup: "released" }), true);
  assert.equal(downloadReady("application/json; charset=utf-8", "json"), true);
  assert.equal(downloadReady("application/yaml", "yaml"), true);
  assert.equal(downloadReady("text/html", "json"), false);
});
