import { useEffect, useState } from "react";
import type { Client } from "../api";
import type { Connection } from "../state";
import { Badge, Blank, Button, Card, Confirm, faultNames, Field, Heading, Link, Notice, outcomeNames, Rows, utcDate } from "../ui";
import { download, historyRoute, isStatus, useAction, useRead } from "./data";
import {
  active, assertionNames, canDownload, caseIntents, evidenceReason, expectation, isRequest, observation, planProgress,
  runAPI, runRoute, states, stepNames, summarizeAssertions,
} from "./model";
import type { Assertion, AssertionResult, CaseResult, Run, RunPage, RunSummary, StepResult } from "./model";
import { AdaptiveTable, Problem, RunStatus, Sections } from "./view";

function formatTime(date?: string) {
  return date ? utcDate(date) + " UTC" : "—";
}

function assertionSummary(testCases: CaseResult[]) {
  const counts = summarizeAssertions(testCases);
  const items = Object.entries(counts).filter(([, count]) => count > 0).map(([outcome, count]) => count + " " + outcome);
  return items.length ? items.join(" · ") : "0 recorded";
}

function useRunDetails(client: Client, items: RunSummary[]) {
  const key = items.map(run => run.id + ":" + run.state).join(",");
  const [collected, setCollected] = useState<{ key: string; results: Map<number, Run | null> }>();
  useEffect(() => {
    if (!key) return;
    const controller = new AbortController();
    const ids = key.split(",").map(item => Number(item.split(":")[0]));
    let results = new Map<number, Run | null>();
    async function read() {
      for (let i = 0; i < ids.length && !controller.signal.aborted; i += 3) {
        const batch = await Promise.all(ids.slice(i, i + 3).map(async id => {
          try { return [id, (await client.data<Run>(runAPI(id), { signal: controller.signal })).data] as const; }
          catch { return [id, null] as const; }
        }));
        if (controller.signal.aborted) return;
        results = new Map([...results, ...batch]);
        setCollected({ key, results });
      }
    }
    void read();
    return () => controller.abort();
  }, [client, key]);
  return collected?.key === key ? collected.results : undefined;
}

export function History({ client, hint }: { client: Client; hint: number }) {
  const [cursors, setCursors] = useState<number[]>([]);
  const before = cursors.at(-1);
  const page = useRead<RunPage>(client, "/test-runs?limit=8" + (before ? "&before=" + before : ""), hint, before ? 0 : 3000);
  const items = page.value?.data.items ?? [];
  const details = useRunDetails(client, items);
  return <>
    <Heading title="Run history" note="Latest 64 persisted runs." />
    <Sections current="history" />
    {page.loading && <Blank>Loading run history…</Blank>}
    <Problem title="Could not load run history" retry={page.reload} error={page.error} />
    {page.value && !items.length && <Blank>{before ? "Older runs are no longer retained." : "No runs have been recorded."}</Blank>}
    {items.length > 0 && <AdaptiveTable label="Run history"
      headings={["Run", "Suite / Case", "Revision", "Started", "Duration", "Outcome", "Assertions", ""]}
      rows={items.map(item => {
        const run = details?.get(item.id);
        const tests = run?.tests ?? [];
        return { key: item.id, cells: [
          <Link className="mono" to={runRoute(item.id)} aria-label={"Open run " + item.id}>#{item.id}</Link>,
          <span className="wrap">{item.suite}{tests.length === 1 ? " / " + tests[0].definition.id :
            tests.length > 1 ? " · " + tests.length + " cases" : ""}</span>,
          <span className="mono">{item.definition_revision}</span>,
          <span className="mono small">{formatTime(run?.started_at ?? item.queued_at)}</span>,
          <span className="mono">{item.duration ?? "—"}</span>,
          <RunStatus state={item.state} />, run ? assertionSummary(tests) : run === null ? "Open run for details" : "Loading…",
          <Link to={runRoute(item.id)}>{run && canDownload(run) ? "JSON report" : "View details"}</Link>,
        ] };
      })} />}
    {(page.value?.data.next_before || cursors.length > 0) && <div className="between table-footer">
      <span>Page {cursors.length + 1}</span><div className="actions">
        <Button disabled={!cursors.length} onClick={() => setCursors(old => old.slice(0, -1))}>Newer runs</Button>
        <Button disabled={!page.value?.data.next_before} onClick={() => {
          const next = page.value?.data.next_before;
          if (next) setCursors(old => [...old, next]);
        }}>Older runs</Button>
      </div>
    </div>}
  </>;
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

function AssertionLine({ result, predicted }: { result: AssertionResult; predicted?: Assertion }) {
  const expected = expectation(predicted);
  const observed = observation(result);
  return <li className="stack-sm">
    <div className="between"><strong>{assertionNames[result.type]}</strong><RunStatus state={result.state} /></div>
    {(expected || observed) && <div className="mono small muted wrap">
      {expected && <>Expected {expected}</>}{expected && observed && " · "}{observed && <>Observed {observed}</>}
    </div>}
    {result.reason && <p className="small">{evidenceReason(result.reason)}</p>}
  </li>;
}

function StepEvidence({ result, test, guidance }: { result: StepResult; test: CaseResult; guidance: Run["diagnostic_guidance"] }) {
  const evidence = result.evidence;
  const definition = test.definition.steps[result.index];
  return <Card title={stepNames[result.kind]}>
    <Rows values={[
      ["Step duration", result.duration],
      ...(evidence ? [
        ["Application response", evidence.status !== undefined ? "HTTP " + evidence.status : "Unavailable"],
        ["Attributed proxy completions", evidence.correlated],
        ["Application duration", evidence.duration ?? "—"],
      ] as const : []),
    ].map(([label, value]) => [label, value])} />
    {result.reason && <Notice title="Step limitation">{evidenceReason(result.reason)}</Notice>}
    {result.assertions.length > 0 && <section className="stack-sm resilience-rule">
      <h3>Assertion results</h3>
      <ul className="resilience-assertions">{result.assertions.map(item =>
        <AssertionLine key={item.index} result={item} predicted={definition && isRequest(definition) ? definition.assertions[item.index] : undefined} />)}</ul>
    </section>}
    {evidence && <section className="stack-sm resilience-rule">
      <h3>Proxy observations</h3>
      {evidence.capture && <Rows values={[
        ["Completions beyond capture limit", evidence.capture.overflow ?? 0],
        ["Pending at window close", evidence.capture.pending ?? 0],
      ]} />}
      {!evidence.observations.length && <p>No matched observations available.</p>}
      {evidence.observations.length > 0 && <>
        <ul className="resilience-proxy-samples">{evidence.observations.map(sample => <li className="between" key={sample.request_id}>
          <div className="mono small wrap">{sample.service || "Unrouted"} · Request #{sample.request_id}
            {sample.fault_after && <span className="muted"> · {sample.fault_after}</span>}</div>
          <div className="actions">
            {sample.fault && <Badge tone="fault">{faultNames[sample.fault]} injected</Badge>}
            {sample.upstream_error && <Badge tone="error">Genuine upstream error</Badge>}
            {!sample.fault && !sample.upstream_error && <Badge>{outcomeNames[sample.outcome]}</Badge>}
            {sample.upstream_responded && <span className="small muted">Upstream responded</span>}
          </div>
        </li>)}</ul>
        <p>{evidence.observations.length} samples shown for {evidence.correlated} attributed proxy completions.</p>
      </>}
      {evidence.limitations.length > 0 && <ul className="resilience-limitations" aria-label="Evidence limitations">
        {evidence.limitations.map(limit => <li key={limit}>{evidenceReason(limit)}</li>)}
      </ul>}
      {Boolean(evidence.diagnostics?.length) && <ul className="resilience-limitations" aria-label="Dependency diagnostics">
        {evidence.diagnostics?.map(item => {
          const action = guidance?.find(help => help.code === item.code)?.guidance;
          return <li key={[item.code, item.expected_service, item.expected_fault].join(":")}>
            <strong>{evidenceReason(item.code)}</strong>
            {item.expected_service && <div>Expected service <code>{item.expected_service}</code> · {item.expected_service_observations} captured</div>}
            {item.observed_service && <div>Observed service <code>{item.observed_service}</code></div>}
            {item.expected_fault && <div>Expected fault <code>{item.expected_fault}</code>
              {item.observed_fault && <> · Observed fault <code>{item.observed_fault}</code></>}</div>}
            {action && <div>{action}</div>}
          </li>;
        })}
      </ul>}
    </section>}
  </Card>;
}

function Timeline({ test, selected, select, running, guidance }: {
  test: CaseResult; selected: number; select: (index: number) => void; running: boolean; guidance: Run["diagnostic_guidance"];
}) {
  const progress = planProgress(test);
  const picked = test.steps.find(step => step.index === selected);
  const recovery = test.steps.flatMap(step => step.assertions.filter(result => result.type === "recovered").map(result => ({ step, result })));
  const assertions = summarizeAssertions([test]);
  return <>
    <div className="resilience-split">
      <Card title="Execution steps">
        <ol className="resilience-steps">
          {test.definition.steps.map((step, index) => {
            const committed = test.steps.find(item => item.index === index);
            return <li key={index}><button type="button" className={index === selected ? "selected" : undefined}
              onClick={() => select(index)} aria-pressed={index === selected}>
              <span><span className="mono muted">{index + 1}.</span> {stepNames[step.kind]}</span>
              {committed ? <RunStatus state={committed.state} /> :
                <Badge>{running && active(test.state) ? index === progress.next ? "Next to record" : "Queued" : "Not recorded"}</Badge>}
            </button></li>;
          })}
        </ol>
      </Card>
      {picked ? <StepEvidence result={picked} test={test} guidance={guidance} /> : <Card title={running ? "Latest persisted update" : "Step evidence"}>
        <p>{progress.saved} of {progress.planned} steps saved.</p>
        <p>{progress.next !== null && running ? "Next unrecorded step · " + stepNames[test.definition.steps[progress.next].kind] :
          "No execution evidence was recorded for this step."}</p>
        <p>{assertions.passed + assertions.failed + assertions.inconclusive} assertions completed</p>
      </Card>}
    </div>
    {recovery.length > 0 && <Card title="Recovery verification">
      <ul className="resilience-assertions">{recovery.map(({ step, result }) => {
        const definition = test.definition.steps[step.index];
        return <AssertionLine key={step.index + ":" + result.index} result={result}
          predicted={definition && isRequest(definition) ? definition.assertions[result.index] : undefined} />;
      })}</ul>
    </Card>}
  </>;
}

const pollActive = (run: Run) => active(run.state);

export function RunDetails({ client, id, hint, connection, reset }: {
  client: Client; id: number; hint: number; connection: Connection; reset: string;
}) {
  const resource = useRead<Run>(client, runAPI(id), hint, 900, pollActive);
  const [testIndex, setTest] = useState<number>();
  const [stepIndex, setStep] = useState<number>();
  const [confirm, setConfirm] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const cancel = useAction();
  const report = useAction();
  const run = resource.value?.data;
  if (!run || isStatus(resource.error, 404)) return <>
    <Heading title={"Run #" + id}><Link className="button secondary" to={historyRoute}>Back to run history</Link></Heading>
    {resource.loading && <Blank>Loading the recorded run…</Blank>}
    {isStatus(resource.error, 404) ? <Notice title="Run details no longer available">
      This run may have been removed from the latest 64 retained reports. <Link to={historyRoute}>Go to run history</Link>
    </Notice> : <Problem title="Could not load run" error={resource.error} retry={resource.reload} />}
  </>;

  const running = active(run.state);
  const selectedCase = testIndex ?? Math.max(0, run.tests.findIndex(test => test.state === run.state));
  const test = run.tests[selectedCase];
  const next = test ? planProgress(test).next : null;
  const chosen = stepIndex ?? (running ? next : test?.steps.find(step => step.state === run.state)?.index) ?? 0;
  const counts = summarizeAssertions(run.tests);
  const unavailable = run.cleanup === "recovery_required";
  return <>
    <Heading title={"Run #" + run.id} note={"Resilience / " + run.suite}>
      <div className="actions">
        <Link className="button secondary" to={historyRoute}>Back to run history</Link>
        {running && !unavailable && <Button tone="danger" disabled={cancel.busy || cancelling} onClick={() => setConfirm(true)}>
          {cancelling ? "Cancellation requested" : "Cancel run"}</Button>}
        {canDownload(run) && <Button disabled={report.busy} onClick={() => void report.perform(() =>
          download(client, runAPI(id) + "/report", "stresswire-run-" + id + ".json", "json"))}>Download JSON</Button>}
      </div>
    </Heading>
    <Problem title="Could not refresh the run" error={resource.error} retry={resource.reload} />
    <Problem title="Could not cancel the run" error={cancel.error} />
    <Problem title="Could not download report" error={report.error} />
    {unavailable && <Notice title="Recovery required" tone="error">The final state could not be saved. Restart Stresswire to reconcile the record.</Notice>}
    {connection !== "live" && <Notice title="Live updates disconnected" tone="neutral">
      {running ? "The console is still checking persisted progress." : "The recorded result remains available."}
    </Notice>}
    {reset && running && <Notice title="Event stream reset" tone="neutral">{reset}</Notice>}
    {run.reason && !unavailable && <Notice title={states[run.state].label} tone={run.state === "execution_error" ? "error" : "warning"}>
      {evidenceReason(run.reason)}
    </Notice>}
    <Card>
      <div className="between">
        <div role="status" aria-label="Run state"><RunStatus state={run.state} /></div>
        {running ? <Elapsed started={run.started_at} /> : <span className="mono">{run.duration ?? "—"}</span>}
      </div>
      <Rows values={[
        ["Definition revision", run.definition_revision], ["Catalog revision", run.catalog_revision],
        ["Started", formatTime(run.started_at ?? run.queued_at)], ["Finished", formatTime(run.completed_at)],
        ["Cleanup", run.cleanup === "released_on_restart" ? "Released on restart" :
          run.cleanup === "released" ? "Released" : unavailable ? "Recovery required" : "Pending"],
        ["Assertions", [counts.passed + " passed", counts.failed + " failed", counts.inconclusive + " inconclusive"].join(" · ")],
      ]} />
    </Card>
    {running && !unavailable && <Notice title="One run at a time" tone="active">
      {cancelling ? "Waiting for a saved terminal outcome." : "You can leave this page and return from Run history."}
    </Notice>}
    {run.tests.length > 1 && <Card><Field label="Recorded test case">
      <select value={selectedCase} onChange={event => { setTest(Number(event.target.value)); setStep(undefined); }}>
        {run.tests.map((item, index) => <option key={item.definition.id} value={index}>{item.definition.id} · {caseIntents[item.intent ?? "legacy"]} · {states[item.state].label}</option>)}
      </select>
    </Field></Card>}
    {test && <>
      <Card title={test.definition.id}>
        <div className="actions">
          <span>Application <code>{test.definition.target}</code></span>
          <span>Intent <code>{caseIntents[test.intent ?? "legacy"]}</code></span>
          {test.definition.scenario && <span>Scenario <code>{test.definition.scenario}</code> · <code>{test.scenario_service}</code></span>}
        </div>
      </Card>
      <Timeline test={test} selected={chosen} select={setStep} running={running} guidance={run.diagnostic_guidance} />
    </>}
    {confirm && <Confirm title="Cancel this run?" note="Completed steps stay available in run history. The runner releases its private scenario scope."
      label="Request cancellation" close={() => setConfirm(false)} apply={() => {
        setConfirm(false);
        void cancel.perform(async () => {
          await client.fetch(runAPI(id) + "/cancel", { method: "POST" });
          setCancelling(true);
          resource.reload();
        }, resource.reload);
      }} />}
  </>;
}
