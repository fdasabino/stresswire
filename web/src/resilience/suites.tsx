import type { FormEvent, ReactNode } from "react";
import { useState } from "react";
import type { Client, Config, Scenario } from "../api";
import { APIError } from "../api";
import {
  Blank,
  Button,
  Card,
  Confirm,
  Field,
  go,
  Heading,
  Link,
  Notice,
  Rows,
} from "../ui";
import {
  download,
  historyRoute,
  isStatus,
  suiteETag,
  suiteList,
  useAction,
  useLatestRun,
  useRead,
} from "./data";
import { TargetSetup, TestEditor } from "./editor";
import { Experiment, Outcomes, validatePlan } from "./experiment";
import type { RunSummary, Step, SuiteRecord, TestCase } from "./model";
import {
  assertionNames,
  caseAPI,
  caseIntents,
  caseRoute,
  directApplicationCase,
  expectation,
  identifierPattern,
  intentSummary,
  isRequest,
  move,
  phaseName,
  root,
  runRoute,
  suiteAPI,
  suiteRoute,
} from "./model";
import {
  AdaptiveTable,
  Problem,
  ReviewDialog,
  Sections,
  StaleReview,
} from "./view";

export type SuiteView = "suite" | "order" | "case" | "new-test" | "edit-test";

const newTestRoute = (id: string) => suiteRoute(id) + "/new-test";
const yamlName = (id: string) => id + ".yaml";

export function Suites({ client }: { client: Client }) {
  const list = useRead<SuiteRecord[]>(client, "/test-suites");
  const [dialog, setDialog] = useState(false);
  return (
    <>
      <Heading title="Resilience">
        <div className="actions">
          <Link className="button secondary" to={root + "/transfer"}>
            YAML transfer
          </Link>
          <Button
            tone="primary"
            onClick={() => setDialog(true)}
            disabled={(list.value?.data.length ?? 0) >= 32}
          >
            New suite
          </Button>
        </div>
      </Heading>
      <Sections current="suites" />
      {list.loading && <Blank>Loading suites…</Blank>}
      <Problem
        title="Could not load suites"
        error={list.error}
        retry={list.reload}
      />
      {list.value &&
        (list.value.data.length ? (
          <AdaptiveTable
            label="Test suites"
            headings={["Suite", "Cases", "Test intent", "Definition revision"]}
            rows={list.value.data.map(({ suite, revision }) => ({
              key: suite.id,
              cells: [
                <Link
                  className="mono wrap"
                  to={suiteRoute(suite.id)}
                  aria-label={"Open suite " + suite.id}
                >
                  {suite.id}
                </Link>,
                suite.tests.length,
                suite.tests.length ? intentSummary(suite.tests) : "—",
                revision,
              ],
            }))}
          />
        ) : (
          <Blank>
            No saved suites. Create a suite or import a YAML definition.
          </Blank>
        ))}
      {dialog && <NewSuite client={client} close={() => setDialog(false)} />}
    </>
  );
}

function NewSuite({ client, close }: { client: Client; close: () => void }) {
  const [id, setID] = useState("");
  const action = useAction();
  function submit(e: FormEvent) {
    e.preventDefault();
    void action.perform(async () => {
      const { data } = await client.json<SuiteRecord>("/test-suites", "POST", {
        id,
        version: 1,
        tests: [],
      });
      close();
      go(suiteRoute(data.suite.id));
    });
  }
  return (
    <ReviewDialog
      title="New suite"
      close={() => {
        if (!action.busy) close();
      }}
    >
      <form className="stack-sm" onSubmit={submit}>
        <Field
          label="Suite ID"
          hint="Start with a lowercase letter. Use letters, digits, hyphens or underscores."
        >
          <input
            autoFocus
            className="mono"
            pattern={identifierPattern}
            maxLength={63}
            required
            value={id}
            disabled={action.busy}
            onChange={(e) => setID(e.target.value)}
          />
        </Field>
        <Problem
          title={
            isStatus(action.error, 409)
              ? "This suite ID is already in use"
              : "Could not create suite"
          }
          error={action.error}
        />
        <div className="actions">
          <Button onClick={close} disabled={action.busy}>
            Cancel
          </Button>
          <Button type="submit" tone="primary" disabled={action.busy}>
            Create suite
          </Button>
        </div>
      </form>
    </ReviewDialog>
  );
}

export function StartButton({
  client,
  api,
  tag,
  label,
  occupied,
  unavailable,
  refresh,
  recheck,
  id,
  tests,
  scenarios,
  catalogTag,
}: {
  client: Client;
  api: string;
  tag: string;
  label: string;
  occupied?: RunSummary;
  unavailable?: string;
  refresh: () => void;
  recheck: () => void;
  id: string;
  tests: TestCase[];
  scenarios: Scenario[];
  catalogTag: string;
}) {
  const action = useAction();
  const [review, setReview] = useState<string>();
  const [uncertain, setUncertain] = useState(false);
  const stale = isStatus(action.error, 412);
  return (
    <div className="resilience-start stack-sm">
      <Button
        tone="primary"
        disabled={
          action.busy ||
          Boolean(occupied) ||
          Boolean(unavailable) ||
          stale ||
          uncertain
        }
        onClick={() =>
          void action.perform(async () => {
            await validatePlan(client, id, tests);
            setReview(catalogTag);
          })
        }
      >
        {action.busy ? "Checking…" : "Review and run"}
      </Button>
      {review === catalogTag && (
        <ReviewDialog
          focusTitle
          title={label + "?"}
          close={() => setReview(undefined)}
        >
          {tests.map((test) => (
            <Experiment key={test.id} test={test} scenarios={scenarios} />
          ))}
          <Outcomes />
          <div className="actions author-footer">
            <Button onClick={() => setReview(undefined)}>Back</Button>
            <Button
              tone="primary"
              disabled={action.busy || Boolean(occupied || unavailable)}
              onClick={() => {
                setReview(undefined);
                void action.perform(
                  async () => {
                    const { data } = await client.data<{ id: number }>(
                      api + "/run",
                      {
                        method: "POST",
                        headers: { "If-Match": tag },
                      },
                    );
                    go(runRoute(data.id));
                  },
                  (error) => {
                    recheck();
                    if (!(error instanceof APIError) || error.status >= 500)
                      setUncertain(true);
                  },
                );
              }}
            >
              {label}
            </Button>
          </div>
        </ReviewDialog>
      )}
      {review && review !== catalogTag && (
        <Notice title="Catalog changed">
          Review the current rules again before starting.
        </Notice>
      )}
      {occupied ? (
        <p className="small">
          One run at a time.{" "}
          <Link to={runRoute(occupied.id)}>View active run</Link>
        </p>
      ) : (
        unavailable && <p className="small">{unavailable}</p>
      )}
      {stale && (
        <Notice title="The saved revision changed">
          Review it before starting.
          <div>
            <Button
              onClick={() => {
                refresh();
                action.clear();
              }}
            >
              Reload saved definition
            </Button>
          </div>
        </Notice>
      )}
      {uncertain && (
        <Notice title="Admission result unavailable">
          Check <Link to={historyRoute}>run history</Link> before retrying.
        </Notice>
      )}
      {!stale && !uncertain && (
        <Problem
          title={
            isStatus(action.error, 409)
              ? "The runner is occupied"
              : "Could not start run"
          }
          error={action.error}
        />
      )}
    </div>
  );
}

function stepSettings(step: Step, scenario?: string) {
  if (isRequest(step)) return step.method + " " + step.path;
  if (step.kind === "wait") return step.duration;
  return step.kind === "activate"
    ? (scenario ?? "—")
    : "Deactivate private scenario";
}

function CaseDetails({
  record,
  test,
  start,
  scenarioService,
}: {
  record: SuiteRecord;
  test: TestCase;
  start: ReactNode;
  scenarioService?: string;
}) {
  const id = record.suite.id;
  return (
    <>
      <Heading title={test.id} note={"Resilience / " + id}>
        <div className="actions">
          <Link
            className="button secondary"
            to={caseRoute(id, test.id) + "/edit"}
          >
            Edit test
          </Link>
          {start}
        </div>
      </Heading>
      <Link to={suiteRoute(id)}>Back to suite</Link>
      <Card title="Target and scenario">
        <Rows
          values={[
            ["Application under test", test.target],
            ["Case intent", caseIntents[test.intent ?? "legacy"]],
            [
              "Dependency scenario",
              test.scenario
                ? test.scenario +
                  (scenarioService ? " · " + scenarioService : "")
                : "—",
            ],
            ["Test timeout", test.timeout],
            ["Definition revision", record.revision],
          ]}
        />
      </Card>
      <section className="stack-sm">
        <h2>Execution plan</h2>
        <ol className="resilience-plan-card card">
          {test.steps.map((step, index) => (
            <li key={index}>
              <details>
                <summary>
                  <span className="mono muted">{index + 1}.</span>{" "}
                  {phaseName(test, step)}{" "}
                  <span className="mono muted">
                    {stepSettings(step, test.scenario)}
                  </span>
                  {isRequest(step) && (
                    <span className="muted small">
                      {step.assertions.length} assertions
                    </span>
                  )}
                </summary>
                {isRequest(step) ? (
                  <div className="stack-sm">
                    <p>
                      Request timeout {step.timeout}
                      {step.observe_for
                        ? " · Observe for " + step.observe_for
                        : ""}
                    </p>
                    <ul>
                      {step.assertions.map((assertion, i) => (
                        <li key={i}>
                          {assertionNames[assertion.type]} ·{" "}
                          {expectation(assertion)}
                        </li>
                      ))}
                    </ul>
                  </div>
                ) : (
                  <p>{stepSettings(step, test.scenario)}</p>
                )}
              </details>
            </li>
          ))}
        </ol>
      </section>
    </>
  );
}

function SuiteOrder({
  client,
  record,
  tag,
  back,
}: {
  client: Client;
  record: SuiteRecord;
  tag: string;
  back: () => void;
}) {
  const id = record.suite.id;
  const [order, setOrder] = useState(record.suite.tests.map((test) => test.id));
  const [revision, setRevision] = useState({ record, tag });
  const action = useAction();
  const stale = isStatus(action.error, 412);
  const byID = new Map(
    revision.record.suite.tests.map((test) => [test.id, test]),
  );
  return (
    <>
      <Heading title="Edit suite" note={id}>
        <Link className="button secondary" to={suiteRoute(id)}>
          Back to suite
        </Link>
      </Heading>
      <Card title="Execution order">
        <p>
          Suite ID <span className="mono">{id}</span> · Editing revision{" "}
          {revision.record.revision}
        </p>
        {!order.length && <p>This suite has no cases to reorder.</p>}
        <ol className="resilience-order">
          {order.map((test, index) => (
            <li key={test} className="between">
              <span className="mono wrap">
                {index + 1}. {test}
              </span>
              <div className="actions">
                <Button
                  aria-label={"Move " + test + " up"}
                  disabled={!index || action.busy}
                  onClick={() => setOrder(move(order, index, index - 1))}
                >
                  Move up
                </Button>
                <Button
                  aria-label={"Move " + test + " down"}
                  disabled={index === order.length - 1 || action.busy}
                  onClick={() => setOrder(move(order, index, index + 1))}
                >
                  Move down
                </Button>
              </div>
            </li>
          ))}
        </ol>
        <Button
          tone="primary"
          disabled={action.busy || stale || order.length < 2}
          onClick={() =>
            void action.perform(async () => {
              await client.json(
                suiteAPI(id),
                "PUT",
                {
                  ...revision.record.suite,
                  tests: order.flatMap((test) => {
                    const saved = byID.get(test);
                    return saved ? [saved] : [];
                  }),
                },
                revision.tag,
              );
              back();
            })
          }
        >
          Save case order
        </Button>
        {!stale && (
          <Problem title="Could not save suite" error={action.error} />
        )}
      </Card>
      <StaleReview
        client={client}
        id={id}
        error={action.error}
        accept={(latest, latestTag) => {
          const ids = latest.suite.tests.map((test) => test.id);
          setOrder((current) => [
            ...current.filter((test) => ids.includes(test)),
            ...ids.filter((test) => !current.includes(test)),
          ]);
          setRevision({ record: latest, tag: latestTag });
          action.clear();
          return true;
        }}
      />
    </>
  );
}

function SuiteDetails({
  client,
  record,
  tag,
  start,
  refresh,
}: {
  client: Client;
  record: SuiteRecord;
  tag: string;
  start: ReactNode;
  refresh: () => void;
}) {
  const { suite, revision } = record;
  const { id, tests } = suite;
  const [remove, setRemove] = useState<string | false | undefined>();
  const [review, setReview] = useState(false);
  const action = useAction();
  const stale = isStatus(action.error, 412);
  return (
    <>
      <Heading title={id} note="Resilience / Suites">
        <div className="actions">
          <Link className="button secondary" to={suiteRoute(id) + "/edit"}>
            Edit suite
          </Link>
          {start}
        </div>
      </Heading>
      <Link to={suiteList}>Back to suites</Link>
      <Card title="Saved definition">
        <Rows
          values={[
            ["Definition revision", revision],
            ["Test cases", tests.length],
          ]}
        />
      </Card>
      <section className="stack-sm">
        <div className="between">
          <h2>Test cases</h2>
          {tests.length < 8 ? (
            <Link className="button secondary" to={newTestRoute(id)}>
              New test
            </Link>
          ) : (
            <p>8-case limit reached</p>
          )}
        </div>
        {tests.length ? (
          <AdaptiveTable
            label="Test cases"
            headings={[
              "Test case",
              "Intent",
              "Application under test",
              "Scenario",
              "Steps",
              "",
            ]}
            rows={tests.map((test) => ({
              key: test.id,
              cells: [
                <Link className="mono wrap" to={caseRoute(id, test.id)}>
                  {test.id}
                </Link>,
                caseIntents[test.intent ?? "legacy"],
                <span className="mono wrap">{test.target}</span>,
                <span className="mono wrap">{test.scenario ?? "—"}</span>,
                test.steps.length,
                <div className="actions">
                  <Link to={caseRoute(id, test.id)}>Open test</Link>
                  <Button
                    tone="text-button"
                    disabled={action.busy || stale}
                    onClick={() => setRemove(test.id)}
                    aria-label={"Delete test " + test.id}
                  >
                    Delete
                  </Button>
                </div>,
              ],
            }))}
          />
        ) : (
          <Blank>This suite is empty. Add a test before running it.</Blank>
        )}
      </section>
      {stale ? (
        <Notice title="The saved suite changed">
          Reload the latest revision before deleting anything.
          <div>
            <Button
              onClick={() => {
                refresh();
                setReview(true);
                action.clear();
              }}
            >
              Reload suite
            </Button>
          </div>
        </Notice>
      ) : (
        <Problem title="Suite operation failed" error={action.error} />
      )}
      {review && (
        <p className="muted">
          Review the current cases and revision before continuing.
        </p>
      )}
      <div className="between">
        <Button
          disabled={action.busy}
          onClick={() =>
            void action.perform(() =>
              download(client, suiteAPI(id) + "/export", yamlName(id), "yaml"),
            )
          }
        >
          Export YAML
        </Button>
        <Button
          tone="danger"
          disabled={action.busy || stale}
          onClick={() => setRemove(false)}
        >
          Delete suite
        </Button>
      </div>
      {remove !== undefined && (
        <Confirm
          title={remove ? "Delete test?" : "Delete suite?"}
          note={
            remove
              ? "Delete " +
                remove +
                " from revision " +
                revision +
                ". Existing run reports are retained."
              : "Delete this suite and its saved test definitions. Existing run reports are retained."
          }
          label={remove ? "Delete test" : "Delete suite"}
          close={() => setRemove(undefined)}
          apply={() => {
            const resource = remove ? caseAPI(id, remove) : suiteAPI(id);
            setRemove(undefined);
            void action.perform(async () => {
              await client.fetch(resource, {
                method: "DELETE",
                headers: { "If-Match": tag },
              });
              if (remove) refresh();
              else go(suiteList);
            });
          }}
        />
      )}
    </>
  );
}

export function SuiteWorkspace({
  client,
  id,
  testID,
  view,
  config,
  catalogTag = "",
  hint,
}: {
  client: Client;
  id: string;
  testID?: string;
  view: SuiteView;
  config?: Config;
  catalogTag?: string;
  hint: number;
}) {
  const data = useRead<SuiteRecord>(client, suiteAPI(id));
  const targetData = useRead<string[]>(client, "/test-targets");
  const recent = useLatestRun(client, hint);
  if (!data.value)
    return (
      <>
        <Heading title="Resilience suite">
          <Link to={suiteList}>Back to suites</Link>
        </Heading>
        {data.loading && <Blank>Loading the saved suite…</Blank>}
        <Problem
          title="Could not open the suite"
          error={data.error}
          retry={data.reload}
        />
      </>
    );
  const tag = suiteETag(data.value.etag);
  const record = data.value.data;
  const test = record.suite.tests.find((item) => item.id === testID);
  const { scenarios, services } = config ?? { scenarios: [], services: [] };
  const targets = targetData.value?.data ?? [];
  const selectedTests = test ? [test] : record.suite.tests;
  const missingTarget = selectedTests.find(
    (item) => !targets.includes(item.target),
  );
  const missingScenario = selectedTests.find(
    (item) =>
      !directApplicationCase(item) &&
      !scenarios.some((scenario) => scenario.name === item.scenario),
  );
  const unavailable = !selectedTests.length
    ? "Add a test before running this suite."
    : !targetData.value
      ? "Application targets could not be loaded."
      : !config
        ? "The dependency catalog is unavailable."
        : !targets.length
          ? "Configure an application in the startup allowlist."
          : missingTarget
            ? "Target " +
              missingTarget.target +
              " is missing from the startup allowlist."
            : missingScenario
              ? "Dependency scenario " +
                missingScenario.scenario +
                " is missing."
              : undefined;
  const start = (
    <StartButton
      key={tag + (test?.id ?? "")}
      client={client}
      api={test ? caseAPI(id, test.id) : suiteAPI(id)}
      tag={tag}
      id={id}
      tests={selectedTests}
      scenarios={scenarios}
      catalogTag={catalogTag}
      label={test ? "Run test" : "Run suite"}
      occupied={recent.occupied}
      unavailable={unavailable}
      refresh={data.reload}
      recheck={recent.reload}
    />
  );
  const back = () => {
    data.reload();
    go(test ? caseRoute(id, test.id) : suiteRoute(id));
  };
  return (
    <>
      <Problem
        title="Could not refresh the suite"
        error={data.error}
        retry={data.reload}
      />
      <Problem
        title="Could not load application targets"
        error={targetData.error}
        retry={targetData.reload}
      />
      {(view === "suite" || view === "case") &&
        targetData.value &&
        (!targets.length || missingTarget) && (
          <TargetSetup target={missingTarget?.target} />
        )}
      {view === "suite" && (
        <SuiteDetails
          client={client}
          record={record}
          tag={tag}
          start={start}
          refresh={data.reload}
        />
      )}
      {view === "order" && (
        <SuiteOrder client={client} record={record} tag={tag} back={back} />
      )}
      {view === "case" && test && (
        <CaseDetails
          record={record}
          test={test}
          start={start}
          scenarioService={
            scenarios.find((item) => item.name === test.scenario)?.service
          }
        />
      )}
      {((view === "edit-test" && test) || view === "new-test") && (
        <TestEditor
          key={test?.id ?? "/new"}
          client={client}
          record={record}
          tag={tag}
          test={test}
          targets={targets}
          scenarios={scenarios}
          catalogTag={catalogTag}
          services={services}
          ready={Boolean(config && targetData.value)}
          saved={(saved) => {
            data.reload();
            go(caseRoute(id, saved));
          }}
        />
      )}
      {(view === "case" || view === "edit-test") && !test && (
        <Blank>
          This test is no longer in the saved suite.{" "}
          <Link to={suiteRoute(id)}>Back to suite</Link>
        </Blank>
      )}
    </>
  );
}
