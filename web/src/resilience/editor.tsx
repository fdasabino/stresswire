import type { FormEvent } from "react";
import { useRef, useState } from "react";
import type { Client, Scenario, Service } from "../api";
import { APIError } from "../api";
import {
  Blank,
  Button,
  Card,
  faultNames,
  Field,
  Heading,
  Link,
  Notice,
  Rows,
} from "../ui";
import { isStatus, useAction } from "./data";
import {
  authoredExpectation,
  Experiment,
  MatchPreview,
  validatePlan,
} from "./experiment";
import type {
  Assertion,
  RequestStep,
  Step,
  SuiteRecord,
  TestCase,
} from "./model";
import {
  allowedHeaders,
  applicationAssertion,
  assertionGroups,
  assertionNames,
  bankingRecipe,
  caseAPI,
  caseIntents,
  caseProblem,
  caseRoute,
  directApplicationCase,
  draftCase,
  expectation,
  identifierPattern,
  isRequest,
  move,
  newAssertion,
  newRequest,
  phaseName,
  purpose,
  recipeSteps,
  suiteAPI,
  suiteRoute,
} from "./model";
import { IntegrationExample } from "./transfer";
import { Problem, ReviewDialog, StaleReview } from "./view";

function SelectID({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: string;
  options: { id: string; text?: string }[];
  onChange: (value: string) => void;
}) {
  const absent = value && !options.some((option) => option.id === value);
  return (
    <Field label={label}>
      <select value={value} onChange={(event) => onChange(event.target.value)}>
        <option value="">Select…</option>
        {absent && <option value={value}>{value} (missing)</option>}
        {options.map((option) => (
          <option key={option.id} value={option.id}>
            {option.text ?? option.id}
          </option>
        ))}
      </select>
    </Field>
  );
}

function StatusSet({
  values,
  edit,
}: {
  values: number[];
  edit: (values: number[]) => void;
}) {
  const [text, setText] = useState(() =>
    values.map((value) => (Number.isNaN(value) ? "" : value)).join(", "),
  );
  return (
    <Field label="Allowed status codes" hint="Separate codes with commas.">
      <input
        className="mono"
        value={text}
        placeholder="200, 202"
        onChange={(event) => {
          const typed = event.target.value;
          setText(typed);
          edit(
            typed
              .split(",")
              .map((token) =>
                /^\s*\d{3}\s*$/.test(token) ? Number(token) : NaN,
              ),
          );
        }}
      />
    </Field>
  );
}

function AssertionFields({
  value,
  edit,
  services,
}: {
  value: Assertion;
  edit: (value: Assertion) => void;
  services: Service[];
}) {
  return (
    <>
      {"status" in value && (
        <Field label="Expected status">
          <input
            className="mono"
            type="number"
            min="200"
            max="599"
            value={Number.isNaN(value.status) ? "" : value.status}
            onChange={(e) =>
              edit({ ...value, status: e.currentTarget.valueAsNumber })
            }
          />
        </Field>
      )}
      {"statuses" in value && (
        <StatusSet
          values={value.statuses}
          edit={(statuses) => edit({ ...value, statuses })}
        />
      )}
      {"service" in value && (
        <SelectID
          label="Dependency service"
          value={value.service}
          options={services.map((service) => ({ id: service.name }))}
          onChange={(service) => edit({ ...value, service })}
        />
      )}
      {"fault" in value && (
        <Field label="Expected fault">
          <select
            value={value.fault}
            onChange={(event) =>
              edit({
                ...value,
                fault: event.target.value as typeof value.fault,
              })
            }
          >
            {Object.entries(faultNames).map(([id, name]) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
        </Field>
      )}
      {"threshold" in value && (
        <Field
          label={
            value.type === "fault_within" ? "Within" : "Duration threshold"
          }
          hint="Up to 15s."
        >
          <input
            className="mono"
            value={value.threshold}
            onChange={(e) => edit({ ...value, threshold: e.target.value })}
          />
        </Field>
      )}
      {"count" in value && (
        <Field label="Request count">
          <input
            className="mono"
            type="number"
            min="0"
            max="128"
            value={Number.isNaN(value.count) ? "" : value.count}
            onChange={(e) =>
              edit({ ...value, count: e.currentTarget.valueAsNumber })
            }
          />
        </Field>
      )}
      {value.type === "header_equals" && (
        <>
          <Field label="Response header">
            <select
              value={
                allowedHeaders.find(
                  (header) =>
                    header.toLowerCase() === value.header.toLowerCase(),
                ) ?? value.header
              }
              onChange={(e) => edit({ ...value, header: e.target.value })}
            >
              {allowedHeaders.map((header) => (
                <option key={header}>{header}</option>
              ))}
            </select>
          </Field>
          <Field label="Expected header value">
            <input
              className="mono"
              value={value.value}
              maxLength={256}
              onChange={(e) => edit({ ...value, value: e.target.value })}
            />
          </Field>
        </>
      )}
      {"pointer" in value && (
        <Field label="JSON pointer" hint="For example /balance.">
          <input
            className="mono"
            value={value.pointer}
            maxLength={256}
            onChange={(e) => edit({ ...value, pointer: e.target.value })}
          />
        </Field>
      )}
      {value.type === "json_equals" && (
        <Field
          label="Expected JSON scalar"
          hint='Use double quotes around strings, such as "fallback".'
        >
          <input
            className="mono"
            maxLength={256}
            value={value.value_json}
            onChange={(e) => edit({ ...value, value_json: e.target.value })}
          />
        </Field>
      )}
    </>
  );
}

function RequestFields({
  value,
  edit,
  services,
  selected,
  select,
  total,
  defaultService,
  applicationOnly,
  guided,
}: {
  value: RequestStep;
  edit: (value: RequestStep) => void;
  services: Service[];
  selected: number;
  select: (index: number) => void;
  total: number;
  defaultService: string;
  applicationOnly: boolean;
  guided: boolean;
}) {
  const assertion = value.assertions[selected];
  const fields = useRef<HTMLDivElement>(null);
  function editAssertion(index: number) {
    select(index);
    requestAnimationFrame(() =>
      fields.current?.querySelector("select")?.focus(),
    );
  }
  function patch(changed: Assertion) {
    edit({
      ...value,
      assertions: value.assertions.map((item, index) =>
        index === selected ? changed : item,
      ),
    });
  }
  return (
    <>
      <div className="resilience-request-fields">
        <Field label="Method">
          <select
            value={value.method}
            onChange={(event) =>
              edit({
                ...value,
                method: event.target.value as RequestStep["method"],
              })
            }
          >
            <option>GET</option>
            <option>HEAD</option>
            <option>POST</option>
          </select>
        </Field>
        <Field label="Application path">
          <input
            className="mono"
            value={value.path}
            maxLength={256}
            onChange={(e) => edit({ ...value, path: e.target.value })}
          />
        </Field>
        <Field label="Request timeout">
          <input
            className="mono"
            value={value.timeout}
            onChange={(e) => edit({ ...value, timeout: e.target.value })}
          />
        </Field>
        <Field label="Observe for" hint="Optional. Up to 2s.">
          <input
            className="mono"
            value={value.observe_for ?? ""}
            onChange={(e) =>
              edit({ ...value, observe_for: e.target.value || undefined })
            }
          />
        </Field>
      </div>
      <div className="between resilience-rule">
        <h3>Assertions</h3>
        <Button
          disabled={value.assertions.length >= 8 || total >= 32}
          onClick={() => {
            edit({
              ...value,
              assertions: [
                ...value.assertions,
                newAssertion("status_equals", defaultService),
              ],
            });
            editAssertion(value.assertions.length);
          }}
        >
          Add assertion
        </Button>
      </div>
      {guided && (
        <div className="assertion-list">
          {Array.from(
            new Set(value.assertions.map((item) => purpose(item.type))),
          ).map((group) => (
            <div key={group}>
              <h3>{group}</h3>
              {value.assertions.map(
                (item, index) =>
                  purpose(item.type) === group && (
                    <button
                      type="button"
                      aria-pressed={selected === index}
                      key={index}
                      onClick={() => editAssertion(index)}
                    >
                      <span>{assertionNames[item.type]}</span>
                      <code>{authoredExpectation(item)}</code>
                    </button>
                  ),
              )}
            </div>
          ))}
        </div>
      )}
      {!guided && value.assertions.length > 1 && (
        <Field label="Selected assertion">
          <select
            value={selected}
            onChange={(event) => select(Number(event.target.value))}
          >
            {value.assertions.map(({ type }, index) => (
              <option key={index} value={index}>
                {index + 1}. {assertionNames[type]}
              </option>
            ))}
          </select>
        </Field>
      )}
      {assertion && (
        <>
          <div
            ref={fields}
            className="resilience-assertion-fields inset"
            key={selected + ":" + assertion.type}
          >
            <Field label="Assertion type">
              <select
                value={assertion.type}
                onChange={(e) =>
                  patch(
                    newAssertion(
                      e.target.value as Assertion["type"],
                      defaultService,
                    ),
                  )
                }
              >
                {assertionGroups.map((group) => {
                  const options = (
                    Object.keys(assertionNames) as Assertion["type"][]
                  ).filter(
                    (type) =>
                      purpose(type) === group &&
                      (applicationOnly
                        ? applicationAssertion(type)
                        : type !== "recovered" || value.kind === "verify"),
                  );
                  return (
                    options.length > 0 && (
                      <optgroup key={group} label={group}>
                        {options.map((type) => (
                          <option key={type} value={type}>
                            {assertionNames[type]}
                          </option>
                        ))}
                      </optgroup>
                    )
                  );
                })}
              </select>
            </Field>
            <AssertionFields
              value={assertion}
              edit={patch}
              services={services}
            />
          </div>
          {value.assertions.length > 1 && (
            <Button
              tone="text-button"
              onClick={() => {
                edit({
                  ...value,
                  assertions: value.assertions.filter(
                    (_, index) => index !== selected,
                  ),
                });
                select(Math.max(0, selected - 1));
              }}
            >
              Remove assertion
            </Button>
          )}
        </>
      )}
    </>
  );
}

export function TargetSetup({ target }: { target?: string }) {
  return (
    <Notice title="Configure an application target">
      List {target ? <code>{target}</code> : "the app under test"} in{" "}
      <code>targets.yaml</code>. Restart the same managed process with{" "}
      <code>--targets targets.yaml</code> to load it.{" "}
      <a
        href="https://github.com/fdasabino/stresswire/blob/main/docs/resilience-testing.md"
        target="_blank"
        rel="noreferrer"
      >
        Target file format ↗
      </a>
    </Notice>
  );
}

type EditorProps = {
  client: Client;
  record: SuiteRecord;
  tag: string;
  test?: TestCase;
  targets: string[];
  scenarios: Scenario[];
  catalogTag: string;
  services: Service[];
  ready: boolean;
  saved: (id: string) => void;
};

export function TestEditor(props: EditorProps) {
  const { test, targets, record, ready } = props;
  const [initial, setInitial] = useState(test);
  if (initial) return <DraftEditor {...props} initial={initial} />;
  return (
    <>
      <Heading title="New test" note={record.suite.id}>
        <Link to={suiteRoute(record.suite.id)} className="button secondary">
          Cancel
        </Link>
      </Heading>
      {!ready ? (
        <Blank>Loading the target allowlist and dependency catalog…</Blank>
      ) : !targets.length ? (
        <TargetSetup />
      ) : (
        <Card title="What do you want to prove?">
          <div className="author-options">
            <button
              type="button"
              onClick={() => setInitial(draftCase("verified", targets[0]))}
            >
              <strong>Fault and response checks</strong>
              <span>
                Check the application response, the intended fault and later
                communication with the same dependency.
              </span>
              <b>Recommended</b>
            </button>
            <button
              type="button"
              onClick={() =>
                setInitial(draftCase("application_only", targets[0]))
              }
            >
              <strong>Application only</strong>
              <span>
                Check what the application returns. No scenario is needed. A
                pass cannot prove a dependency fault or recovery.
              </span>
            </button>
          </div>
          <p>
            Saving a test sends no application requests. You review the
            experiment before starting a run.
          </p>
        </Card>
      )}
    </>
  );
}

function DraftEditor({
  client,
  record,
  tag,
  test,
  targets,
  scenarios,
  catalogTag,
  services,
  ready,
  saved,
  initial,
}: EditorProps & { initial: TestCase }) {
  const [draft, setDraft] = useState(initial);
  const [mode, setMode] = useState<"setup" | "guided" | "advanced">(
    test ? "advanced" : "setup",
  );
  const [started, setStarted] = useState(Boolean(test));
  const [review, setReview] = useState<string>();
  const [confirmed, setConfirmed] = useState(false);
  const guided = mode === "guided";
  const setup = mode === "setup";
  const scenario = scenarios.find((item) => item.name === draft.scenario);
  const recipe =
    !started &&
    draft.intent === "verified" &&
    bankingRecipe(draft.target, scenario);
  const anchor = useRef<HTMLDivElement>(null);
  const [basis, setBasis] = useState({ revision: record.revision, tag });
  const [stepIndex, setStepIndex] = useState(0);
  const [assertionIndex, setAssertionIndex] = useState(0);
  const [validation, setValidation] = useState("");
  const alert = useRef<HTMLDivElement>(null);
  const action = useAction();
  const id = record.suite.id;
  const path = test ? caseRoute(id, test.id) : suiteRoute(id);
  const stale = isStatus(action.error, 412);
  const direct =
    directApplicationCase(draft) &&
    draft.steps.every((step) => step.kind === "request");
  const targetService = scenario?.service ?? services[0]?.name ?? "";
  const maxSteps = draft.steps.length >= 16;
  const current = draft.steps[stepIndex];
  const count = draft.steps.filter((step) => step.kind === "request").length;
  const total = draft.steps.reduce(
    (n, step) => n + (isRequest(step) ? step.assertions.length : 0),
    0,
  );
  function changeMode(next: typeof mode, index = stepIndex) {
    setMode(next);
    if (index !== stepIndex) select(index);
    requestAnimationFrame(() => anchor.current?.focus());
  }
  function begin(useRecipe: boolean) {
    if (!started) {
      if (draft.intent !== "verified" && draft.intent !== "application_only")
        return;
      const steps =
        useRecipe && scenario
          ? recipeSteps(draft.target, scenario)
          : draftCase(draft.intent, draft.target, scenario).steps;
      update({ steps });
      setStarted(true);
    }
    changeMode("guided", 0);
  }
  function update(patch: Partial<TestCase>) {
    setDraft((old) => ({ ...old, ...patch }));
    setValidation("");
    if (!stale) action.clear();
    setConfirmed(false);
    setReview(undefined);
  }
  function select(index: number) {
    setStepIndex(index);
    setAssertionIndex(0);
  }
  function editStep(step: Step) {
    update({
      steps: draft.steps.map((item, index) =>
        index === stepIndex ? step : item,
      ),
    });
  }
  function addStep(kind: "request" | "wait") {
    const index = direct
      ? draft.steps.length
      : draft.steps.findIndex(
          (step) =>
            step.kind === (kind === "request" ? "deactivate" : "verify"),
        );
    const steps = [...draft.steps];
    steps.splice(
      index,
      0,
      kind === "request"
        ? newRequest("request")
        : { kind: "wait", duration: "100ms" },
    );
    update({ steps });
    select(index);
  }
  function moveStep(offset: number) {
    update({ steps: move(draft.steps, stepIndex, stepIndex + offset) });
    select(stepIndex + offset);
  }
  function displayValidation(error: {
    message: string;
    stepIndex?: number;
    assertionIndex?: number;
  }) {
    if (error.stepIndex !== undefined && draft.steps[error.stepIndex]) {
      select(error.stepIndex);
      if (error.assertionIndex !== undefined)
        setAssertionIndex(error.assertionIndex);
    }
    if (error.stepIndex === undefined && guided) setMode("setup");
    setValidation(error.message);
    requestAnimationFrame(() => alert.current?.focus());
  }
  function failed(error: unknown) {
    if (!(error instanceof APIError) || error.status !== 422) return;
    const step = /steps\[(\d+)\]/.exec(error.message);
    const assertion = /assertions\[(\d+)\]/.exec(error.message);
    if (error.message.includes("require fault_injected")) {
      displayValidation({
        stepIndex: draft.steps.findIndex((item) => item.kind === "request"),
        message:
          "Add Expected fault injected alongside an application check in the same Request under fault step.",
      });
      return;
    }
    if (error.message.includes("require a recovered")) {
      displayValidation({
        stepIndex: draft.steps.length - 1,
        message:
          "Add Dependency communication in Verify recovery and enter the allowed application statuses.",
      });
      return;
    }
    displayValidation({
      message: error.message,
      stepIndex: step ? Number(step[1]) : undefined,
      assertionIndex: assertion ? Number(assertion[1]) : undefined,
    });
  }
  function submit(e: FormEvent) {
    e.preventDefault();
    if (!started || stale || action.busy || setup || review === catalogTag)
      return;
    if (
      !test &&
      draft.intent !== "verified" &&
      draft.intent !== "application_only"
    )
      return;
    const problem = caseProblem(
      draft,
      targets,
      scenarios.map((item) => item.name),
      services.map((item) => item.name),
    );
    if (problem) {
      displayValidation(problem);
      return;
    }
    setValidation("");
    setConfirmed(false);
    void action.perform(async () => {
      await validatePlan(client, id, [draft]);
      setReview(catalogTag);
    }, failed);
  }
  function save() {
    if (!confirmed || review !== catalogTag || stale) return;
    setReview(undefined);
    void action.perform(async () => {
      await client.json<SuiteRecord>(
        test ? caseAPI(id, test.id) : suiteAPI(id) + "/tests",
        test ? "PUT" : "POST",
        draft,
        basis.tag,
      );
      saved(draft.id);
    }, failed);
  }
  return (
    <form className="stack resilience-editor" onSubmit={submit} noValidate>
      <div tabIndex={-1} ref={anchor} className="author-anchor">
        <Heading
          title={test ? "Edit test" : "New test"}
          note={
            id +
            (test ? " / " + test.id : "") +
            " · " +
            caseIntents[draft.intent ?? "legacy"]
          }
        >
          <div className="actions">
            <Link className="button secondary" to={path}>
              Cancel
            </Link>
            {started && (
              <Button
                disabled={action.busy}
                onClick={() =>
                  changeMode(mode === "advanced" ? "guided" : "advanced")
                }
              >
                {mode === "advanced" ? "Guided editor" : "Advanced editor"}
              </Button>
            )}
          </div>
        </Heading>
      </div>
      {(!draft.intent || draft.intent === "legacy") && (
        <Notice title="Legacy test" tone="neutral">
          Edits keep the original intent and assertions. To change the contract,
          review and import an explicitly updated YAML definition.
        </Notice>
      )}
      {review && review !== catalogTag && (
        <Notice title="Catalog changed">
          Review the current rules again before saving.
        </Notice>
      )}
      {review === catalogTag && (
        <ReviewDialog
          focusTitle
          title="Review test"
          close={() => setReview(undefined)}
        >
          <Experiment test={draft} scenarios={scenarios} />
          <label className="author-confirm">
            <input
              type="checkbox"
              checked={confirmed}
              onChange={(event) => setConfirmed(event.target.checked)}
            />
            I confirm these requests and expectations apply to my application.
          </label>
          <div className="actions author-footer">
            <Button onClick={() => setReview(undefined)}>
              Back to editing
            </Button>
            <Button
              tone="primary"
              disabled={!confirmed || action.busy || stale}
              onClick={save}
            >
              {test ? "Save changes" : "Create test"}
            </Button>
          </div>
        </ReviewDialog>
      )}
      {!ready && (
        <Blank>Loading the target allowlist and dependency catalog…</Blank>
      )}
      {ready && !targets.length && <TargetSetup />}
      {ready && !direct && !scenarios.length && (
        <Notice title="Create a dependency scenario">
          {services.length ? (
            <Link to="/scenarios/create/new">
              Add a scenario for a saved service
            </Link>
          ) : (
            <Link to="/services/create/new">Add a service first</Link>
          )}
          .
        </Notice>
      )}
      {validation && (
        <div ref={alert} tabIndex={-1}>
          <Notice title="Check the test definition" tone="error">
            {validation}
          </Notice>
        </div>
      )}
      {!validation && !stale && (
        <Problem title="Could not save test" error={action.error} />
      )}
      <StaleReview
        client={client}
        id={id}
        error={action.error}
        accept={(latest, latestTag) => {
          if (test && !latest.suite.tests.some((item) => item.id === test.id))
            return false;
          setBasis({ revision: latest.revision, tag: latestTag });
          action.clear();
          return true;
        }}
        render={(latest) => {
          const current = latest.suite.tests.find(
            (item) => item.id === test?.id,
          );
          return current ? (
            <>
              <Rows
                values={[
                  ["Intent", caseIntents[current.intent ?? "legacy"]],
                  ["Application", current.target],
                  ["Dependency scenario", current.scenario],
                  ["Test timeout", current.timeout],
                ]}
              />
              <ol className="resilience-order-preview">
                {current.steps.map((step, index) => (
                  <li key={index}>
                    {phaseName(current, step)}
                    {isRequest(step) && (
                      <>
                        {" "}
                        · {step.method} {step.path} · Timeout {step.timeout}
                        <ul>
                          {step.assertions.map((assertion, item) => (
                            <li key={item}>
                              {assertionNames[assertion.type]} ·{" "}
                              {expectation(assertion)}
                            </li>
                          ))}
                        </ul>
                      </>
                    )}
                  </li>
                ))}
              </ol>
            </>
          ) : (
            <p>
              {test
                ? "This case is missing from the latest suite."
                : latest.suite.tests.length + " saved cases in this revision."}
            </p>
          );
        }}
      />
      <fieldset className="stack" disabled={action.busy}>
        {!guided && (
          <Card title="Test configuration">
            {!test && (
              <Field label="Test ID">
                <input
                  className="mono"
                  pattern={identifierPattern}
                  maxLength={63}
                  value={draft.id}
                  onChange={(e) => update({ id: e.target.value })}
                />
              </Field>
            )}
            <div className="resilience-case-fields">
              <SelectID
                label="Application under test"
                value={draft.target}
                options={targets.map((id) => ({ id }))}
                onChange={(target) => update({ target })}
              />
              {(!direct ||
                (!started &&
                  draft.intent === "application_only" &&
                  scenarios.length > 0)) && (
                <SelectID
                  label="Dependency scenario"
                  value={draft.scenario ?? ""}
                  options={scenarios.map((s) => ({
                    id: s.name,
                    text: s.name + " · " + s.service,
                  }))}
                  onChange={(scenario) => update({ scenario })}
                />
              )}
              <Field label="Test timeout">
                <input
                  className="mono"
                  value={draft.timeout}
                  onChange={(e) => update({ timeout: e.target.value })}
                />
              </Field>
            </div>
            {scenario && <MatchPreview scenario={scenario} />}
            {started &&
              draft.intent === "verified" &&
              scenario &&
              draft.steps.some(
                (step) =>
                  isRequest(step) &&
                  step.assertions.some(
                    (item) =>
                      item.type === "fault_injected" &&
                      !scenario.rules.some(
                        (rule) => rule.fault.type === item.fault,
                      ),
                  ),
              ) && (
                <Notice title="Check the expected fault">
                  The selected scenario has no rule for one of the expected
                  faults. Review the request assertions or choose a different
                  scenario.
                </Notice>
              )}
            {draft.intent === "application_only" && (
              <p>
                {!started &&
                  "Leave the scenario empty for direct application requests. "}
                Only application behaviour is checked.
              </p>
            )}
            {!direct && (
              <div>
                <strong>Propagate the test context</strong>
                <p>
                  The run activates faults privately and leaves live activation
                  unchanged. Forward <code>X-Stresswire-Test-Context</code> on
                  relevant calls through Stresswire. Missing propagation can
                  make dependency assertions inconclusive.
                </p>
                <IntegrationExample />
              </div>
            )}
            {setup && (
              <div className="actions">
                <Button
                  tone="primary"
                  disabled={!ready || !draft.target || (!direct && !scenario)}
                  onClick={() => begin(false)}
                >
                  {started ? "Return to steps" : "Configure requests"}
                </Button>
                {recipe && (
                  <Button onClick={() => begin(true)}>
                    Use banking recipe
                  </Button>
                )}
              </div>
            )}
            {recipe && (
              <p>
                For the bundled banking example only. GET /snapshot should
                return fallback with reason <code>{recipe}</code>, then live
                data. Review and edit the suggested checks before saving.
              </p>
            )}
          </Card>
        )}
        {!setup && (
          <div className="resilience-split">
            <Card className="step-navigator">
              <div className="between">
                <h2>{guided ? "Test steps" : "Execution plan"}</h2>
                {guided && (
                  <Button
                    tone="text-button"
                    onClick={() => changeMode("setup")}
                  >
                    Edit setup
                  </Button>
                )}
              </div>
              {guided && (
                <div className="between">
                  <p className="wrap small">
                    {draft.target}
                    {scenario &&
                      " · " + scenario.service + " / " + scenario.name}
                  </p>
                  <span className="mono small muted">
                    Step {stepIndex + 1} of {draft.steps.length}
                  </span>
                </div>
              )}
              <ol className="resilience-steps resilience-desktop-plan">
                {draft.steps.map((step, index) => (
                  <li key={index}>
                    <button
                      type="button"
                      className={index === stepIndex ? "selected" : undefined}
                      aria-pressed={index === stepIndex}
                      onClick={() => select(index)}
                    >
                      <span className="mono muted">{index + 1}.</span>{" "}
                      {phaseName(draft, step)}
                    </button>
                  </li>
                ))}
              </ol>
              <div className="resilience-compact-plan">
                <Field label="Selected step">
                  <select
                    value={stepIndex}
                    onChange={(e) => select(Number(e.target.value))}
                  >
                    {draft.steps.map((step, index) => (
                      <option key={index} value={index}>
                        {index + 1}. {phaseName(draft, step)}
                      </option>
                    ))}
                  </select>
                </Field>
              </div>
              {!guided && (
                <div className="actions">
                  <Button
                    disabled={maxSteps}
                    onClick={() => addStep("request")}
                  >
                    Add request step
                  </Button>
                  {!direct && (
                    <Button disabled={maxSteps} onClick={() => addStep("wait")}>
                      Add recovery wait
                    </Button>
                  )}
                </div>
              )}
            </Card>
            <Card title={phaseName(draft, current)}>
              {guided && isRequest(current) && (
                <p>
                  {direct
                    ? "Choose how to call the application and what it should return."
                    : current.kind === "baseline"
                      ? "Check normal behaviour before the fault. Use the application path, even if the dependency uses a different path."
                      : current.kind === "verify"
                        ? draft.intent === "verified"
                          ? "Set allowed application statuses. A dependency 404 can still count as communication. Add a check for live data if the application must stop serving a fallback."
                          : "Check the application after the fault is removed."
                        : draft.intent === "verified"
                          ? "Pair an application expectation with the intended fault on this request. Select a check to edit it."
                          : "Check how the application responds during private activation."}
                </p>
              )}
              {current.kind === "activate" && scenario && (
                <MatchPreview scenario={scenario} />
              )}
              {!guided &&
                (current.kind === "request" || current.kind === "wait") && (
                  <div className="actions">
                    <Button
                      disabled={
                        draft.steps[stepIndex - 1]?.kind !== current.kind
                      }
                      onClick={() => moveStep(-1)}
                    >
                      Move step up
                    </Button>
                    <Button
                      disabled={
                        draft.steps[stepIndex + 1]?.kind !== current.kind
                      }
                      onClick={() => moveStep(1)}
                    >
                      Move step down
                    </Button>
                    <Button
                      tone="text-button"
                      disabled={current.kind === "request" && count <= 1}
                      onClick={() => {
                        update({
                          steps: draft.steps.filter(
                            (_, index) => index !== stepIndex,
                          ),
                        });
                        select(Math.max(0, stepIndex - 1));
                      }}
                    >
                      Remove step
                    </Button>
                  </div>
                )}
              {isRequest(current) ? (
                <RequestFields
                  key={stepIndex}
                  value={current}
                  edit={editStep}
                  services={services}
                  selected={assertionIndex}
                  select={setAssertionIndex}
                  total={total}
                  defaultService={targetService}
                  guided={guided}
                  applicationOnly={draft.intent === "application_only"}
                />
              ) : current.kind === "wait" ? (
                <Field label="Wait duration" hint="Up to 15s.">
                  <input
                    className="mono"
                    value={current.duration}
                    onChange={(e) =>
                      editStep({ ...current, duration: e.target.value })
                    }
                  />
                </Field>
              ) : (
                <p>
                  {current.kind === "activate"
                    ? "Apply the dependency scenario inside this run’s private scope."
                    : "Release the fault for the verification request. The live operator scenario stays as configured."}
                </p>
              )}
            </Card>
          </div>
        )}
      </fieldset>
      {!setup && (
        <div className="between author-footer">
          <small className="mono muted">Suite revision {basis.revision}</small>
          <div className="actions">
            {guided && (
              <Button
                disabled={action.busy}
                onClick={() =>
                  stepIndex
                    ? changeMode("guided", stepIndex - 1)
                    : changeMode("setup")
                }
              >
                Back
              </Button>
            )}
            {guided && stepIndex < draft.steps.length - 1 ? (
              <Button
                tone="primary"
                disabled={action.busy}
                onClick={() => changeMode("guided", stepIndex + 1)}
              >
                Next step
              </Button>
            ) : (
              <Button
                key="review"
                type="submit"
                tone="primary"
                disabled={
                  action.busy ||
                  stale ||
                  !ready ||
                  !targets.length ||
                  (!direct && !scenarios.length)
                }
              >
                {action.busy ? "Checking…" : "Review test"}
              </Button>
            )}
          </div>
        </div>
      )}
    </form>
  );
}
