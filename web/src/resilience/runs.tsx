import { useEffect, useState } from "react";
import type { Client } from "../api";
import { summaryDuration } from "../duration";
import type { Connection } from "../state";
import {
  Blank,
  Button,
  Card,
  Confirm,
  Field,
  Heading,
  Link,
  Notice,
  Rows,
  utcDate,
} from "../ui";
import {
  download,
  historyRoute,
  isStatus,
  useAction,
  useLatestRun,
  useRead,
} from "./data";
import { CaseEvidence } from "./evidence";
import type { Run, RunPage } from "./model";
import {
  active,
  canDownload,
  evidenceReason,
  intentSummary,
  root,
  runAPI,
  runHistoryAPI,
  runRoute,
  states,
  summarizeAssertions,
  summarizeIntents,
} from "./model";
import {
  AdaptiveTable,
  Problem,
  RunStatus,
  Sections,
  TestIntent,
} from "./view";

function formatTime(date?: string) {
  return date ? utcDate(date) + " UTC" : "—";
}

function assertionSummary(
  counts: Partial<ReturnType<typeof summarizeAssertions>>,
) {
  const items = (["passed", "failed", "inconclusive"] as const)
    .filter((outcome) => counts[outcome])
    .map((outcome) => counts[outcome] + " " + outcome);
  return items.length ? items.join(" · ") : "0 recorded";
}

export function ResilienceOverview({
  client,
  hint,
}: {
  client: Client;
  hint: number;
}) {
  const { latest, error, loading } = useLatestRun(client, hint, true);
  return (
    <Card title="Resilience testing">
      <div className="between">
        <div className="actions">
          {latest ? (
            <>
              <Link className="mono wrap" to={runRoute(latest.id)}>
                Run #{latest.id} · {latest.suite}
              </Link>
              <RunStatus state={latest.state} />
              <TestIntent>
                {summarizeIntents(latest.history?.intents ?? [])}
              </TestIntent>
            </>
          ) : (
            <p>
              {error ? (
                "Run history is currently unavailable."
              ) : loading ? (
                "Loading recent runs…"
              ) : (
                <>
                  No recent run to show.{" "}
                  <Link to={root}>
                    Test fallback and recovery in an isolated suite
                  </Link>
                  .
                </>
              )}
            </p>
          )}
        </div>
        <Link to={historyRoute} className="button secondary">
          View run history
        </Link>
      </div>
    </Card>
  );
}

export function History({ client, hint }: { client: Client; hint: number }) {
  const [cursors, setCursors] = useState<number[]>([]);
  const before = cursors.at(-1);
  const page = useRead<RunPage>(
    client,
    runHistoryAPI(8, before),
    before ? 0 : hint,
  );
  const items = page.value?.data.items ?? [];
  return (
    <>
      <Heading title="Run history" note="Latest 64 persisted runs." />
      <Sections current="history" />
      {page.loading && <Blank>Loading run history…</Blank>}
      <Problem
        title="Could not load run history"
        retry={page.reload}
        error={page.error}
      />
      {page.value && !items.length && (
        <Blank>
          {before
            ? "Older runs are no longer retained."
            : "No runs have been recorded."}
        </Blank>
      )}
      {items.length > 0 && (
        <AdaptiveTable
          label="Run history"
          headings={[
            "Run",
            "Suite / Case",
            "Revision",
            "Started",
            "Duration",
            "Outcome",
            "Test intent",
            "Assertions",
            "",
          ]}
          rows={items.map((item) => {
            const history = item.history;
            return {
              key: item.id,
              cells: [
                <Link
                  className="mono"
                  to={runRoute(item.id)}
                  aria-label={"Open run " + item.id}
                >
                  #{item.id}
                </Link>,
                <span className="wrap">
                  {item.suite}
                  {history?.case_id
                    ? " / " + history.case_id
                    : history && history.case_count > 1
                      ? " · " + history.case_count + " cases"
                      : ""}
                </span>,
                <span className="mono">{item.definition_revision}</span>,
                <span className="mono small">
                  {formatTime(history?.started_at ?? item.queued_at)}
                </span>,
                <span className="mono">{summaryDuration(item.duration)}</span>,
                <RunStatus state={item.state} />,
                summarizeIntents(history?.intents ?? []),
                history ? assertionSummary(history.assertions) : "—",
                <Link to={runRoute(item.id)}>View details</Link>,
              ],
            };
          })}
        />
      )}
      {(page.value?.data.next_before || cursors.length > 0) && (
        <div className="between table-footer">
          <span>Page {cursors.length + 1}</span>
          <div className="actions">
            <Button
              disabled={!cursors.length}
              onClick={() => setCursors((old) => old.slice(0, -1))}
            >
              Newer runs
            </Button>
            <Button
              disabled={!page.value?.data.next_before}
              onClick={() => {
                const next = page.value?.data.next_before;
                if (next) setCursors((old) => [...old, next]);
              }}
            >
              Older runs
            </Button>
          </div>
        </div>
      )}
    </>
  );
}

function Elapsed({ started }: { started?: string }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!started) return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [started]);
  if (!started) return <span className="mono muted">Awaiting start</span>;
  const elapsed = Math.max(0, Math.floor((now - Date.parse(started)) / 1000));
  return <span className="mono muted">Elapsed {elapsed} s</span>;
}

const pollActive = (run: Run) => active(run.state);

export function RunDetails({
  client,
  id,
  hint,
  connection,
  reset,
}: {
  client: Client;
  id: number;
  hint: number;
  connection: Connection;
  reset: string;
}) {
  const resource = useRead<Run>(client, runAPI(id), hint, 900, pollActive);
  const [testIndex, setTest] = useState<number>();
  const [confirm, setConfirm] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const cancel = useAction();
  const report = useAction();
  const run = resource.value?.data;
  if (!run || isStatus(resource.error, 404))
    return (
      <>
        <Heading title={"Run #" + id}>
          <Link className="button secondary" to={historyRoute}>
            Back to run history
          </Link>
        </Heading>
        {resource.loading && <Blank>Loading the recorded run…</Blank>}
        {isStatus(resource.error, 404) ? (
          <Notice title="Run details no longer available">
            This run may have been removed from the latest 64 retained reports.{" "}
            <Link to={historyRoute}>Go to run history</Link>
          </Notice>
        ) : (
          <Problem
            title="Could not load run"
            error={resource.error}
            retry={resource.reload}
          />
        )}
      </>
    );

  const running = active(run.state);
  const selectedCase =
    testIndex ??
    Math.max(
      0,
      run.tests.findIndex((test) => test.state === run.state),
    );
  const test = run.tests[selectedCase];
  const genericReason =
    run.reason === "insufficient_evidence" || run.reason === "assertion_failed";
  const unavailable = run.cleanup === "recovery_required";
  return (
    <>
      <Heading title={"Run #" + run.id} note={"Resilience / " + run.suite}>
        <div className="actions">
          <Link className="button secondary" to={historyRoute}>
            Back to run history
          </Link>
          {running && !unavailable && (
            <Button
              tone="danger"
              disabled={cancel.busy || cancelling}
              onClick={() => setConfirm(true)}
            >
              {cancelling ? "Cancellation requested" : "Cancel run"}
            </Button>
          )}
          {canDownload(run) && (
            <Button
              disabled={report.busy}
              onClick={() =>
                void report.perform(() =>
                  download(
                    client,
                    runAPI(id) + "/report",
                    "stresswire-run-" + id + ".json",
                    "json",
                  ),
                )
              }
            >
              Download JSON
            </Button>
          )}
          {canDownload(run) && (
            <Button
              disabled={report.busy}
              onClick={() =>
                void report.perform(() =>
                  download(
                    client,
                    runAPI(id) + "/report/junit",
                    "stresswire-run-" + id + ".xml",
                    "xml",
                  ),
                )
              }
            >
              Download JUnit
            </Button>
          )}
        </div>
      </Heading>
      <Problem
        title="Could not refresh the run"
        error={resource.error}
        retry={resource.reload}
      />
      <Problem title="Could not cancel the run" error={cancel.error} />
      <Problem title="Could not download report" error={report.error} />
      {unavailable && (
        <Notice title="Recovery required" tone="error">
          The final state could not be saved. Restart Stresswire to reconcile
          the record.
        </Notice>
      )}
      {connection !== "live" && (
        <Notice title="Live updates disconnected" tone="neutral">
          {running
            ? "The console is still checking persisted progress."
            : "The recorded result remains available."}
        </Notice>
      )}
      {reset && running && (
        <Notice title="Event stream reset" tone="neutral">
          {reset}
        </Notice>
      )}
      <Card className="run-overview">
        <div className="between">
          <div className="actions">
            <div role="status" aria-label="Run state">
              <RunStatus state={run.state} />
            </div>
            <TestIntent>{intentSummary(run.tests)}</TestIntent>
            <span className="muted">
              Assertions · {assertionSummary(summarizeAssertions(run.tests))}
            </span>
          </div>
          <div className="actions">
            {running ? (
              <Elapsed started={run.started_at} />
            ) : (
              <span className="mono">{summaryDuration(run.duration)}</span>
            )}
            <span>
              Cleanup ·{" "}
              {run.cleanup === "released_on_restart"
                ? "Released on restart"
                : run.cleanup === "released"
                  ? "Released"
                  : unavailable
                    ? "Recovery required"
                    : "Pending"}
            </span>
          </div>
        </div>
        {run.reason && !genericReason && !unavailable && (
          <p role="status">{evidenceReason(run.reason)}</p>
        )}
        <details>
          <summary>
            Run details · Definition revision {run.definition_revision}
          </summary>
          {run.reason && genericReason && <p>{evidenceReason(run.reason)}</p>}
          <Rows
            values={[
              ["Catalog revision", run.catalog_revision],
              ["Started", formatTime(run.started_at ?? run.queued_at)],
              ["Finished", formatTime(run.completed_at)],
              ["Duration", run.duration ?? "—"],
            ]}
          />
        </details>
        {run.tests.length > 1 && (
          <Field label="Recorded test case">
            <select
              value={selectedCase}
              onChange={(event) => setTest(Number(event.target.value))}
            >
              {run.tests.map((item, index) => (
                <option key={item.definition.id} value={index}>
                  {item.definition.id} · {states[item.state].label}
                </option>
              ))}
            </select>
          </Field>
        )}
      </Card>
      {running && !unavailable && (
        <Notice title="One run at a time" tone="active">
          {cancelling
            ? "Waiting for a saved terminal outcome."
            : "You can leave this page and return from Run history."}
        </Notice>
      )}
      {test && (
        <CaseEvidence
          client={client}
          runID={run.id}
          showOutcome={run.tests.length > 1 || test.state !== run.state}
          key={test.definition.id}
          test={test}
          running={running}
          guidance={run.diagnostic_guidance}
        />
      )}
      {confirm && (
        <Confirm
          title="Cancel this run?"
          note="Completed steps stay available in run history. The runner releases its private scenario scope."
          label="Request cancellation"
          close={() => setConfirm(false)}
          apply={() => {
            setConfirm(false);
            void cancel.perform(async () => {
              await client.fetch(runAPI(id) + "/cancel", { method: "POST" });
              setCancelling(true);
              resource.reload();
            }, resource.reload);
          }}
        />
      )}
    </>
  );
}
