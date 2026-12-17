import { useEffect, useId, useMemo, useState } from "react";
import type { Entry, Fault, RequestEntry, Scenario } from "./api";
import { summaryDuration } from "./duration";
import type { ServiceView } from "./routing";
import { ObservationNote, Setup } from "./routing";
import type { useOperatorData, useTraffic } from "./state";
import {
  actionName,
  Badge,
  Blank,
  Button,
  Card,
  faultNames,
  faultSummary,
  Heading,
  Link,
  Notice,
  outcomeNames,
  Outcomes,
  Rows,
  scenarioPath,
  Table,
  trafficPath,
  utcDate,
  utcTime,
} from "./ui";

type Operator = ReturnType<typeof useOperatorData>;
type TrafficState = ReturnType<typeof useTraffic>;

function Trend({
  entries,
  incomplete,
}: {
  entries: Entry[];
  incomplete: boolean;
}) {
  const summaryID = useId();
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const bins = Array.from({ length: 30 }, () => 0);
  for (const entry of entries) {
    if (entry.kind !== "request_completed") continue;
    const age = Math.max(0, now - Date.parse(entry.at));
    if (age < 60000) bins[29 - Math.floor(age / 2000)]++;
  }
  const ceiling = Math.max(2, Math.ceil(Math.max(...bins) / 2) * 2);
  return (
    <Card className="trend">
      <div className="between">
        <h2>Request completions</h2>
        <span className="muted small">Streamed events · last 60 s</span>
      </div>
      <svg
        viewBox="0 0 700 164"
        role="img"
        aria-label={
          bins.reduce((a, b) => a + b, 0) +
          " retained completions in the last minute"
        }
        aria-describedby={summaryID}
      >
        {[20, 72, 124].map((y, index) => (
          <g key={y}>
            <line x1="38" x2="690" y1={y} y2={y} className="gridline" />
            <text x="30" y={y + 3} textAnchor="end">
              {ceiling - (index * ceiling) / 2}
            </text>
          </g>
        ))}
        {bins.map((count, i) => (
          <rect
            key={i}
            x={42 + i * 21.5}
            y={124 - (104 * count) / ceiling}
            width="17"
            height={(104 * count) / ceiling}
            rx="2"
            className={i === 29 ? "bar last" : "bar"}
          >
            <title>{count} completions</title>
          </rect>
        ))}
        <text x="39" y="146">
          −60 s
        </text>
        <text x="252" y="146">
          −40 s
        </text>
        <text x="467" y="146">
          −20 s
        </text>
        <text x="690" y="146" textAnchor="end">
          Now
        </text>
      </svg>
      <p className="sr-only" id={summaryID}>
        {[60, 40, 20]
          .map((start, index) => {
            const count = bins
              .slice(index * 10, (index + 1) * 10)
              .reduce((sum, bin) => sum + bin, 0);
            return `${start} to ${start - 20} seconds ago: ${count}.`;
          })
          .join(" ")}
        {incomplete && " Some completions may be missing from this window."}
      </p>
      {incomplete && (
        <small className="muted">
          Some completions may be missing from this window.
        </small>
      )}
    </Card>
  );
}

function ActiveScenarios({ scenarios }: { scenarios?: Scenario[] }) {
  const active = scenarios?.filter((scenario) => scenario.enabled);
  return (
    <Card className="active-card">
      <div className="between">
        <h2>Active scenarios</h2>
        <Link to="/scenarios">View scenarios</Link>
      </div>
      {!active ? (
        <p>Loading scenarios…</p>
      ) : active.length === 0 ? (
        <p>No scenarios are active.</p>
      ) : (
        <ul className="active-list">
          {active.slice(0, 3).map((scenario) => (
            <li key={scenario.name}>
              <Link className="mono strong" to={scenarioPath(scenario.name)}>
                {scenario.name}
              </Link>
              <p>
                {scenario.service} · {scenario.rules.length}{" "}
                {scenario.rules.length === 1 ? "rule" : "rules"}
              </p>
              <div className="badges">
                <Badge tone="fault">
                  {faultSummary(scenario.rules[0].fault)}
                </Badge>
                <small>
                  {(scenario.rules[0].fault.probability ?? 1) * 100}%
                  probability
                </small>
              </div>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

function EventRows({
  entries,
  selected,
  compact = false,
}: {
  entries: Entry[];
  selected?: number;
  compact?: boolean;
}) {
  if (!entries.length)
    return <Blank>No matching events in the loaded window.</Blank>;
  return (
    <Table
      label={compact ? "Recent outcomes" : "Traffic events"}
      headings={[
        "Time (UTC)",
        "Service",
        "Method",
        "Sanitized path",
        "Status",
        "Outcome",
      ]}
      className="event-table"
    >
      {entries.map((entry) => {
        const request =
          entry.kind === "request_completed" ? entry.request : undefined;
        const change =
          entry.kind === "configuration_changed" ? entry.change : undefined;
        return (
          <tr
            key={entry.sequence}
            className={
              selected === entry.sequence
                ? "selected"
                : change
                  ? "change-event"
                  : undefined
            }
          >
            <td className="mono">{utcTime(entry.at)}</td>
            <td className="mono">
              {request?.service ?? change?.resource ?? "—"}
            </td>
            <td className="mono">{request?.method ?? "—"}</td>
            <td className="mono">
              {request ? (
                <Link
                  to={trafficPath(entry.sequence, compact)}
                  aria-label={"Inspect request " + request.request_id}
                  aria-current={
                    selected === entry.sequence ? "true" : undefined
                  }
                >
                  {request.path || "—"}
                </Link>
              ) : (
                "—"
              )}
            </td>
            <td className="mono">{request?.status || "—"}</td>
            <td>
              {request ? (
                <Outcomes request={request} />
              ) : (
                <Badge>{actionName(change?.action ?? "")}</Badge>
              )}
            </td>
          </tr>
        );
      })}
    </Table>
  );
}

export function Overview({
  operator,
  traffic,
  evidence,
}: {
  operator: Operator;
  traffic: TrafficState;
  evidence: ServiceView["evidence"];
}) {
  const counts = operator.metrics;
  const recent = traffic.entries
    .filter((entry) => entry.kind === "request_completed")
    .slice(-5)
    .reverse();
  const oldest = traffic.entries[0];
  const incomplete =
    traffic.connection !== "live" ||
    Boolean(traffic.gap) ||
    Boolean(
      traffic.retention.dropped &&
      oldest &&
      Date.parse(oldest.at) > Date.now() - 60000,
    );
  const config = operator.catalog?.config;
  if (!config)
    return (
      <Blank>
        {operator.loadError
          ? "Configuration unavailable."
          : "Loading overview…"}
      </Blank>
    );
  if (traffic.connection === "connecting")
    return <Blank>Loading retained traffic…</Blank>;
  const services = config.services;
  const connected = traffic.connection === "live";
  const observed = services.some(
    (service) => evidence.get(service.name)?.success,
  );
  const started = Boolean(
    counts?.total_requests ||
    recent.length ||
    config.scenarios.some((s) => s.enabled),
  );
  const setup = connected && !operator.loadError && !observed;
  const metricsTime = operator.metricsAt?.toISOString().slice(11, 19);
  return (
    <>
      <Heading title="Overview">
        <div className="actions">
          {services.length > 0 && (
            <Link className="button secondary" to="/services">
              {services.length} {services.length === 1 ? "service" : "services"}
            </Link>
          )}
          {(started || !setup) && (
            <Link className="button primary" to="/traffic">
              Open live traffic
            </Link>
          )}
        </div>
      </Heading>
      {!connected && (
        <ObservationNote
          connection={traffic.connection}
          gap={Boolean(traffic.gap)}
        />
      )}
      {setup && !started && (
        <Setup service={services[0]} listen={config.server.listen} />
      )}
      {setup && started && (
        <div className="overview-tip between">
          <span>
            {!services.length
              ? "No services configured."
              : "No successful, fault-free response for the current routes in this window."}
          </span>
          <Link to={services.length ? "/services" : "/services/create/new"}>
            {services.length ? "Check routing" : "Add first service"}
          </Link>
        </div>
      )}
      {(started || !setup) && (
        <>
          <section className="stat-section">
            <div className="between">
              <h2>Since process start</h2>
              <span className="muted">
                {metricsTime
                  ? "Totals read at " + metricsTime + " UTC · every 5s"
                  : "Waiting for process totals…"}
              </span>
            </div>
            <dl className="stats">
              {(
                [
                  ["Total requests", counts?.total_requests, ""],
                  ["Forwarded", counts?.forwarded_requests, ""],
                  ["Injected faults", counts?.injected_faults, "violet"],
                  ["Upstream errors", counts?.upstream_errors, "red"],
                  ["Cancelled", counts?.cancelled_requests, ""],
                ] as const
              ).map(([label, count, tone]) => (
                <div key={label} className="stat">
                  <dt>{label}</dt>
                  <dd className={"mono " + tone}>
                    {count?.toLocaleString() ?? "—"}
                  </dd>
                </div>
              ))}
            </dl>
          </section>
          <div className="split-wide">
            <Trend entries={traffic.entries} incomplete={incomplete} />
            <ActiveScenarios scenarios={operator.catalog?.config.scenarios} />
          </div>
          <section className="stack-sm">
            <h2>Recent outcomes</h2>
            {!recent.length ? (
              <Blank>No request completions have been loaded.</Blank>
            ) : (
              <EventRows entries={recent} compact />
            )}
          </section>
        </>
      )}
    </>
  );
}

function Inspector({ entry }: { entry: RequestEntry }) {
  const request = entry.request;
  return (
    <Card className="inspector">
      <div className="between">
        <h2>Request #{request.request_id}</h2>
        <Outcomes request={request} />
      </div>
      <strong className="mono wrap">
        {request.method} {request.path}
      </strong>
      <Link to={trafficPath(entry.sequence, true)}>Open request details</Link>
      <Rows
        values={[
          ["Status", request.status || "—"],
          ["Captured revision", request.revision],
          ["Scenario", request.scenario],
          ["Started", utcTime(request.started_at) + " UTC"],
          ["Duration", summaryDuration(request.duration)],
          [
            "Upstream duration",
            request.forwarded
              ? summaryDuration(request.upstream_duration)
              : "—",
          ],
          ["Upstream dispatched", request.forwarded ? "Yes" : "No"],
        ]}
      />
    </Card>
  );
}

export function RequestDetails({ entry }: { entry: RequestEntry }) {
  const request = entry.request;
  return (
    <>
      <Heading
        title={"Request #" + request.request_id}
        note={request.service ?? "Unrouted request"}
      >
        <Link className="button secondary" to={trafficPath(entry.sequence)}>
          Back to live traffic
        </Link>
      </Heading>
      <section className="request-summary" aria-label="Request outcome">
        <div className="between">
          <strong className={request.upstream_error ? "red" : undefined}>
            {request.status ? "HTTP " + request.status : "No final HTTP status"}
          </strong>
          <Outcomes request={request} />
        </div>
        <strong className="mono request-target">
          {request.method} {request.path}
        </strong>
        <span className="muted">
          {request.forwarded
            ? "Dispatched to upstream"
            : "No upstream dispatch"}
        </span>
      </section>
      <div className="split">
        <Card title="Routing and scenario">
          <Rows
            values={[
              ["Service", request.service],
              ["Scenario", request.scenario],
              ["Captured revision", request.revision],
              ["Event sequence", entry.sequence],
              ["Outcome", request.outcome],
            ]}
          />
        </Card>
        <Card title="Timing and delivery">
          <Rows
            values={[
              ["Started (UTC)", utcDate(request.started_at)],
              ["Recorded (UTC)", utcDate(entry.at)],
              ["Request duration", request.duration],
              [
                "Upstream time to headers",
                request.forwarded ? request.upstream_duration : "—",
              ],
              ["Genuine upstream error", request.upstream_error ? "Yes" : "No"],
            ]}
          />
        </Card>
      </div>
      <Notice
        title={
          request.fault === "latency" && request.upstream_error
            ? "Latency injection followed by upstream failure"
            : "Retained request metadata"
        }
        tone="neutral"
      >
        Headers, queries and bodies are omitted from retained events.
      </Notice>
    </>
  );
}

function Filter({
  label,
  all,
  value,
  options,
  onChange,
}: {
  label: string;
  all: string;
  value: string;
  options: Array<[string, string]>;
  onChange: (value: string) => void;
}) {
  return (
    <select
      aria-label={label}
      value={value}
      onChange={(event) => onChange(event.target.value)}
    >
      <option value="">{all}</option>
      {options.map(([id, name]) => (
        <option value={id} key={id}>
          {name}
        </option>
      ))}
    </select>
  );
}

export function Traffic({
  traffic,
  serviceIDs,
  sequence,
  details,
  initialService = "",
}: {
  traffic: TrafficState;
  serviceIDs: string[];
  sequence?: number;
  details?: boolean;
  initialService?: string;
}) {
  const [service, setService] = useState(initialService);
  const [method, setMethod] = useState("");
  const [outcome, setOutcome] = useState("");
  const [fault, setFault] = useState("");
  const [visible, setVisible] = useState(50);
  const allEntries = traffic.entries;
  const cached = useMemo(() => {
    const services = new Set(serviceIDs);
    const methods = new Set<string>();
    for (const entry of allEntries) {
      if (entry.kind !== "request_completed") continue;
      if (entry.request.service) services.add(entry.request.service);
      methods.add(entry.request.method);
    }
    return { services: [...services].sort(), methods: [...methods].sort() };
  }, [allEntries, serviceIDs]);

  const selected = allEntries.find(
    (entry): entry is RequestEntry =>
      entry.kind === "request_completed" && entry.sequence === sequence,
  );
  if (details) {
    if (selected) return <RequestDetails entry={selected} />;
    return (
      <>
        <Heading title="Request details">
          <Link className="button secondary" to="/traffic">
            Back to live traffic
          </Link>
        </Heading>
        <Blank>
          {traffic.connection === "connecting"
            ? "Loading retained events…"
            : "This request is outside the loaded event window."}
        </Blank>
      </>
    );
  }
  const filtered = allEntries
    .filter((entry) =>
      entry.kind === "request_completed"
        ? (!service || entry.request.service === service) &&
          (!method || entry.request.method === method) &&
          (!outcome || entry.request.outcome === outcome) &&
          (!fault || entry.request.fault === fault)
        : !service && !method && !outcome && !fault,
    )
    .reverse();
  const noRequests = !allEntries.some(
    (entry) => entry.kind === "request_completed",
  );
  const { earliest, latest, dropped } = traffic.retention;
  const streamText = {
    live: "Live stream",
    connecting: "Connecting to stream",
    disconnected: "Disconnected · reconnecting",
    capacity: "Live streams at capacity · retrying",
  };
  const filter = (set: (value: string) => void) => (value: string) => {
    set(value);
    setVisible(50);
  };
  return (
    <>
      <Heading title="Live traffic" />
      {traffic.reset && (
        <Notice title="Event stream reset" tone="neutral">
          {traffic.reset}
        </Notice>
      )}
      {traffic.gap && (
        <Notice
          title={
            (
              traffic.gap.last_missing -
              traffic.gap.first_missing +
              1
            ).toLocaleString() + " events overwritten"
          }
        >
          Sequences {traffic.gap.first_missing}–{traffic.gap.last_missing} were
          lost. Replay resumes at sequence {traffic.gap.earliest}. Process
          counters remain available.
        </Notice>
      )}
      <div className="traffic-controls">
        <div
          className={
            "stream-status between " +
            (traffic.connection === "live" ? "active" : "warning")
          }
        >
          <span role="status">
            <span className="dot" aria-hidden="true" />
            {streamText[traffic.connection]}
          </span>
          <span className="mono small">
            {(earliest ? latest - earliest + 1 : 0).toLocaleString()} retained ·{" "}
            {dropped.toLocaleString()} overwritten
          </span>
        </div>
        <div
          className="actions filters"
          role="group"
          aria-label="Filter loaded events"
        >
          <Filter
            label="Service filter"
            all="All services"
            value={service}
            options={cached.services.map((id) => [id, id])}
            onChange={filter(setService)}
          />
          <Filter
            label="Method filter"
            all="All methods"
            value={method}
            options={cached.methods.map((id) => [id, id])}
            onChange={filter(setMethod)}
          />
          <Filter
            label="Outcome filter"
            all="All outcomes"
            value={outcome}
            options={Object.entries(outcomeNames)}
            onChange={filter(setOutcome)}
          />
          <Filter
            label="Fault filter"
            all="All faults"
            value={fault}
            options={Object.entries(faultNames) as [Fault["type"], string][]}
            onChange={filter(setFault)}
          />
          <small className="muted">Filters apply to loaded events</small>
        </div>
      </div>
      {sequence && !selected && (
        <Blank>This request is outside the loaded event window.</Blank>
      )}
      <div className="split-wide traffic-split">
        {selected && <Inspector entry={selected} />}
        <div className="traffic-list stack-sm">
          {noRequests && traffic.connection === "live" && (
            <Blank>
              No requests in the loaded window.{" "}
              {serviceIDs.length ? (
                <Link to="/services">Find your service’s proxy URL</Link>
              ) : (
                <Link to="/services/create/new">
                  Add a service to route traffic
                </Link>
              )}
            </Blank>
          )}
          {allEntries.length === 0 && traffic.connection === "connecting" ? (
            <Blank>Loading retained events…</Blank>
          ) : (
            (filtered.length > 0 ||
              !noRequests ||
              traffic.connection !== "live") && (
              <EventRows
                entries={filtered.slice(0, visible)}
                selected={sequence}
              />
            )
          )}
          {filtered.length > visible && (
            <Button onClick={() => setVisible(visible + 50)}>
              Show older loaded events
            </Button>
          )}
        </div>
      </div>
    </>
  );
}
