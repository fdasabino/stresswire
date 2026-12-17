import type { FormEvent } from "react";
import { useId, useRef, useState } from "react";
import type { Client, Fault, Rule, Scenario, Service } from "./api";
import { APIError, message } from "./api";
import type { ServiceView } from "./routing";
import { LastRequest, ObservationNote, Routing } from "./routing";
import { proxyBase, proxyURL } from "./serviceEvidence";
import type { Catalog } from "./state";
import {
  Badge,
  Blank,
  Button,
  Card,
  Confirm,
  CopyValue,
  faultNames,
  faultSummary,
  Field,
  go,
  Heading,
  Link,
  Notice,
  Pager,
  revisionNumber,
  scenarioPath,
  servicePath,
  Table,
} from "./ui";

export type ControlProps = {
  client: Client;
  catalog: Catalog;
  refresh: () => Promise<Catalog>;
};

type Issue = { message: string; stale: boolean; conflict: boolean };

export function useWrite(refresh: ControlProps["refresh"]) {
  const working = useRef(false);
  const [busy, setBusy] = useState(false);
  const [issue, setIssue] = useState<Issue>();
  async function run(work: () => Promise<unknown>, done?: () => void) {
    if (working.current) return;
    working.current = true;
    setBusy(true);
    setIssue(undefined);
    try {
      await work();
    } catch (error) {
      const stale = error instanceof APIError && error.status === 412;
      const conflict = error instanceof APIError && error.status === 409;
      setIssue({ message: message(error), stale, conflict });
      working.current = false;
      setBusy(false);
      return;
    }
    try {
      await refresh();
    } catch {
      setIssue({
        message: "The change was committed. Reload to see the current catalog.",
        stale: false,
        conflict: false,
      });
    }
    working.current = false;
    setBusy(false);
    done?.();
  }
  return { busy, issue, run, clear: () => setIssue(undefined) };
}

function Failure({ issue }: { issue?: Issue }) {
  if (!issue) return null;
  return (
    <Notice
      tone={issue.stale || issue.conflict ? "warning" : "error"}
      title={
        issue.stale
          ? "Configuration revision changed"
          : issue.conflict
            ? "Configuration conflict"
            : "Request failed"
      }
    >
      {issue.message}
    </Notice>
  );
}

function RevisionReview({
  issue,
  refresh,
  kind,
  id,
  onRebase,
}: {
  issue?: Issue;
  refresh: ControlProps["refresh"];
  kind: "service" | "scenario";
  id?: string;
  onRebase: (latest: Catalog) => void;
}) {
  const [latest, setLatest] = useState<Catalog>();
  const [error, setError] = useState("");
  const [reading, setReading] = useState(false);
  if (!issue?.stale) return <Failure issue={issue} />;
  const record =
    latest && id
      ? (kind === "service"
          ? latest.config.services
          : latest.config.scenarios
        ).find((value) => value.name === id)
      : undefined;
  async function review() {
    setReading(true);
    setError("");
    try {
      setLatest(await refresh());
    } catch (error) {
      setError(message(error));
    } finally {
      setReading(false);
    }
  }
  return (
    <div className="stack-sm">
      <Notice title="Configuration revision changed">
        Your draft is still here. Review the current {kind} before retrying.
      </Notice>
      <div>
        <Button onClick={() => void review()} disabled={reading}>
          {reading ? "Loading latest…" : "Review latest"}
        </Button>
      </div>
      {error && (
        <Notice title="Could not load configuration" tone="error">
          {error}
        </Notice>
      )}
      {latest && (
        <Card title={"Revision " + revisionNumber(latest.etag)}>
          {record ? (
            <pre className="code">{JSON.stringify(record, null, 2)}</pre>
          ) : (
            <p>
              {id
                ? "This resource was deleted. Copy any draft values you need before leaving."
                : "Review your draft against the latest catalog before retrying creation."}
            </p>
          )}
          {(!id || record) && (
            <Button
              onClick={() => {
                onRebase(latest);
                setLatest(undefined);
              }}
            >
              Keep draft on this revision
            </Button>
          )}
        </Card>
      )}
    </div>
  );
}

export function Services({
  catalog,
  evidence,
  connection,
  gap,
}: { catalog: Catalog } & ServiceView) {
  const { services, scenarios, server } = catalog.config;
  const active = new Map(
    scenarios
      .filter((scenario) => scenario.enabled)
      .map((scenario) => [scenario.service, scenario.name]),
  );
  return (
    <>
      <Heading
        title="Services"
        note="Route application calls to HTTP or HTTPS dependencies."
      >
        {services.length > 0 && (
          <Link to="/services/create/new" className="button primary">
            Add service
          </Link>
        )}
      </Heading>
      {!services.length ? (
        <section className="empty-service">
          <h2>No services configured</h2>
          <p>
            Give a dependency a route like <code>/bank</code>. Your application
            will call the proxy instead of the upstream directly.
          </p>
          <p className="mono small">Proxy listener · {server.listen}</p>
          <Link to="/services/create/new" className="button primary">
            Add service
          </Link>
        </section>
      ) : (
        <section className="stack-sm">
          <ObservationNote connection={connection} gap={gap} />
          <Pager
            items={services}
            label="services"
            render={(visible) => (
              <Table
                label="Service catalog"
                className="service-table"
                headings={[
                  "Service / route",
                  "Upstream / timeout",
                  "Active scenario",
                  "Last observed",
                  "",
                ]}
              >
                {visible.map((service) => (
                  <tr key={service.name}>
                    <td>
                      <strong className="mono">{service.name}</strong>
                      <code>{service.route}</code>
                    </td>
                    <td>
                      <span className="mono">{service.upstream}</span>
                      <small>Timeout {service.timeout ?? "10s"}</small>
                    </td>
                    <td>
                      <Badge
                        tone={active.has(service.name) ? "active" : "neutral"}
                      >
                        {active.get(service.name) ?? "No active scenario"}
                      </Badge>
                    </td>
                    <td>
                      <span className="compact-label">Last observed</span>
                      <LastRequest
                        observation={evidence.get(service.name)}
                        loading={connection === "connecting"}
                      />
                    </td>
                    <td>
                      <Link
                        className="button secondary"
                        to={servicePath(service.name)}
                        aria-label={"Open " + service.name}
                      >
                        Open
                      </Link>
                    </td>
                  </tr>
                ))}
              </Table>
            )}
          />
        </section>
      )}
    </>
  );
}

export function ServiceDetails({
  client,
  catalog,
  refresh,
  service,
  evidence,
  connection,
  gap,
}: ControlProps & ServiceView & { service: Service }) {
  const linked = catalog.config.scenarios.filter(
    (scenario) => scenario.service === service.name,
  );
  const [confirmed, setConfirmed] = useState<string>();
  const write = useWrite(refresh);
  const path = servicePath(service.name);
  const [refreshing, setRefreshing] = useState(false);
  const [reviewError, setReviewError] = useState("");
  async function review() {
    setRefreshing(true);
    try {
      await refresh();
      write.clear();
      setReviewError("");
    } catch (error) {
      setReviewError(message(error));
    } finally {
      setRefreshing(false);
    }
  }
  return (
    <>
      <Heading title={service.name}>
        <div className="actions">
          <Link to="/services" className="button secondary">
            All services
          </Link>
          <Link to={path + "/edit"} className="button primary">
            Edit service
          </Link>
        </div>
      </Heading>
      <div className="service-detail">
        <section>
          <Routing listen={catalog.config.server.listen} service={service} />
          <dl className="route-meta">
            <div>
              <dt>Proxy route</dt>
              <dd className="mono wrap">{service.route}</dd>
            </div>
            <div>
              <dt>Timeout</dt>
              <dd className="mono">{service.timeout ?? "10s"}</dd>
            </div>
          </dl>
        </section>
        <section className="stack-sm">
          <h2>Last observed request</h2>
          <ObservationNote connection={connection} gap={gap} />
          <LastRequest
            observation={evidence.get(service.name)}
            detail
            loading={connection === "connecting"}
          />
          <Link
            className="button secondary"
            to={"/traffic/service/" + encodeURIComponent(service.name)}
          >
            View recent traffic
          </Link>
        </section>
      </div>
      <section className="stack-sm">
        <div className="between">
          <h2>Referencing scenarios</h2>
          <Link to="/scenarios">View scenarios</Link>
        </div>
        {linked.length ? (
          <Table
            className="linked-table"
            label="Referencing scenarios"
            headings={["Scenario", "State", "Rules", ""]}
          >
            {linked.map((scenario) => (
              <tr key={scenario.name}>
                <td className="mono">{scenario.name}</td>
                <td>
                  <Badge tone={scenario.enabled ? "active" : "neutral"}>
                    {scenario.enabled ? "Active" : "Inactive"}
                  </Badge>
                </td>
                <td>
                  {scenario.rules.length}{" "}
                  {scenario.rules.length === 1 ? "rule" : "rules"}
                </td>
                <td>
                  <Link to={scenarioPath(scenario.name)}>Open scenario</Link>
                </td>
              </tr>
            ))}
          </Table>
        ) : (
          <p>
            No scenarios reference this service.{" "}
            {evidence.get(service.name)?.success ? (
              <>
                After a successful forward, try a controlled fault or{" "}
                <Link to="/resilience">run a resilience test</Link>.
              </>
            ) : (
              "Observe a normal response before trying a fault."
            )}
          </p>
        )}
      </section>
      <section className="service-removal">
        <p>
          {linked.length
            ? "Move or remove the referencing scenarios first. Inactive scenarios also prevent deletion."
            : "Deleting this service removes its proxy route for new requests."}
        </p>
        <Failure issue={write.issue} />
        {reviewError && (
          <Notice title="Could not refresh" tone="error">
            {reviewError}
          </Notice>
        )}
        {write.issue?.stale || write.issue?.conflict ? (
          <Button disabled={refreshing} onClick={() => void review()}>
            Review latest
          </Button>
        ) : (
          <Button
            tone="danger"
            disabled={linked.length > 0 || write.busy}
            onClick={() => setConfirmed(catalog.etag)}
          >
            Delete service
          </Button>
        )}
      </section>
      {confirmed && (
        <Confirm
          title="Delete this service?"
          note={"Remove " + service.name + " and its proxy route."}
          label="Delete service"
          close={() => setConfirmed(undefined)}
          apply={() => {
            setConfirmed(undefined);
            void write.run(
              () => client.mutate(path, "DELETE", confirmed),
              () => go("/services"),
            );
          }}
        />
      )}
    </>
  );
}

export function ServiceEditor({
  client,
  catalog,
  refresh,
  service,
}: ControlProps & { service?: Service }) {
  const [draft, setDraft] = useState<Service>(
    service ?? { name: "", route: "", upstream: "", timeout: "" },
  );
  const [etag, setETag] = useState(catalog.etag);
  const write = useWrite(refresh);
  const path = service ? servicePath(service.name) : "/services";
  const removed = Boolean(
    service &&
    !catalog.config.services.some((value) => value.name === service.name),
  );

  const routeField = useRef<HTMLInputElement>(null);
  const [routeError, setRouteError] = useState("");
  const listen = catalog.config.server.listen;
  const url = proxyURL(listen, draft.route);
  const preview = !routeError && url;
  const input = (field: keyof Service) => ({
    value: draft[field] ?? "",
    onChange: (event: FormEvent<HTMLInputElement>) => {
      const value = event.currentTarget.value;
      if (field === "route") setRouteError("");
      setDraft((old) => ({ ...old, [field]: value }));
    },
  });
  function submit(event: FormEvent) {
    event.preventDefault();
    const conflict = catalog.config.services.find(
      (item) => item.name !== service?.name && item.route === draft.route,
    );
    // Let the server report stale writes before comparing against a newer catalog.
    const problem = !url
      ? "Use a path like /bank, without spaces, dot segments or a trailing slash."
      : conflict && catalog.etag === etag
        ? "Already used by " + conflict.name + ". Choose a different route."
        : "";
    if (problem) {
      setRouteError(problem);
      routeField.current?.focus();
      return;
    }
    const value = { ...draft, timeout: draft.timeout || undefined };
    void write.run(
      () => client.json<Service>(path, service ? "PUT" : "POST", value, etag),
      () => go(servicePath(value.name)),
    );
  }
  return (
    <>
      <Heading
        title={service ? "Edit service" : "Add service"}
        note="Map a proxy route to one dependency."
      />
      <form className="service-editor" onSubmit={submit}>
        <div className="service-inputs">
          {removed && (
            <Notice title="This service was deleted">
              Your draft is still available to copy.
            </Notice>
          )}
          <fieldset className="service-fields" disabled={write.busy}>
            <Field
              label="Service ID"
              hint={
                service
                  ? "Saved IDs are fixed."
                  : "A permanent name for scenarios and traffic. Start with a lowercase letter, then use a–z, 0–9, - or _."
              }
            >
              <input
                className="mono"
                {...input("name")}
                placeholder="bank"
                required
                pattern="[a-z][a-z0-9_\-]{0,62}"
                readOnly={Boolean(service)}
                maxLength={63}
              />
            </Field>
            <Field
              label="Upstream URL"
              hint="The HTTP or HTTPS base URL your app calls today. Omit credentials and queries."
            >
              <input
                className="mono"
                type="url"
                autoComplete="off"
                spellCheck={false}
                {...input("upstream")}
                placeholder="http://127.0.0.1:8092"
                required
              />
            </Field>
            <div className="field-with-error">
              <Field
                label="Proxy route"
                hint="A unique prefix. Stresswire removes it before forwarding."
              >
                <input
                  className="mono"
                  {...input("route")}
                  ref={routeField}
                  aria-invalid={Boolean(routeError)}
                  aria-describedby={routeError ? "route-error" : undefined}
                  placeholder="/bank"
                  required
                  maxLength={256}
                />
              </Field>
              {routeError && (
                <span className="red small" role="alert" id="route-error">
                  {routeError}
                </span>
              )}
            </div>
            <Field
              label="Timeout"
              hint="Limit for faults and the upstream call together. Defaults to 10s."
            >
              <input className="mono" {...input("timeout")} placeholder="10s" />
            </Field>
          </fieldset>
          <div className="route-preview">
            <h2>{preview ? "Proxy URL after saving" : "Proxy listener"}</h2>
            {preview ? (
              <CopyValue key={preview} label="Copy proxy URL" value={preview} />
            ) : (
              <code className="mono wrap">{proxyBase(listen)}</code>
            )}
            <p>
              {preview
                ? "Use this base URL in your app after saving. Keep the rest of the request path."
                : "Enter a route to preview the URL your application will call."}
            </p>
          </div>
        </div>
        <div className="service-save stack-sm">
          <RevisionReview
            issue={write.issue}
            refresh={refresh}
            kind="service"
            id={service?.name}
            onRebase={(latest) => {
              setETag(latest.etag);
              setRouteError("");
              write.clear();
            }}
          />
          <div className="between">
            <small className="mono muted">
              Editing revision {revisionNumber(etag)}
            </small>
            <div className="actions">
              <Link className="button secondary" to={path}>
                Cancel
              </Link>
              <Button
                tone="primary"
                type="submit"
                disabled={write.busy || write.issue?.stale || removed}
              >
                {write.busy
                  ? "Saving…"
                  : service
                    ? "Save changes"
                    : "Create service"}
              </Button>
            </div>
          </div>
        </div>
      </form>
    </>
  );
}

export function Scenarios({
  client,
  catalog,
  refresh,
  chosen,
}: ControlProps & { chosen?: string }) {
  const { scenarios, services } = catalog.config;
  const write = useWrite(refresh);
  const requested = scenarios.find((scenario) => scenario.name === chosen);
  const active =
    requested && !requested.enabled
      ? scenarios.find(
          (scenario) =>
            scenario.service === requested.service && scenario.enabled,
        )
      : undefined;
  const [retrying, setRetrying] = useState(false);
  const [retryError, setRetryError] = useState("");
  async function review() {
    setRetrying(true);
    try {
      await refresh();
      write.clear();
      setRetryError("");
    } catch (error) {
      setRetryError(message(error));
    } finally {
      setRetrying(false);
    }
  }

  function toggle(scenario: Scenario) {
    const current = scenarios.find(
      (other) => other.service === scenario.service && other.enabled,
    );
    if (!scenario.enabled && current && current.name !== scenario.name) {
      go(scenarioPath(scenario.name) + "/activate");
      return;
    }
    const action = scenario.enabled ? "deactivate" : "activate";
    void write.run(
      () =>
        client.mutate(
          scenarioPath(scenario.name) + "/" + action,
          "POST",
          catalog.etag,
        ),
      () => {
        if (chosen) go("/scenarios");
      },
    );
  }

  const operation = (
    <>
      <Failure issue={write.issue} />
      {retryError && (
        <Notice title="Could not refresh" tone="error">
          {retryError}
        </Notice>
      )}
      {(write.issue?.stale || write.issue?.conflict) && (
        <div>
          <Button onClick={() => void review()} disabled={retrying}>
            Review latest
          </Button>
        </div>
      )}
    </>
  );

  if (chosen)
    return (
      <>
        <Heading title="Activate scenario" note={"Scenarios / " + chosen} />
        {!requested ? (
          <Blank>
            This scenario is unavailable.{" "}
            <Link to="/scenarios">Back to scenarios</Link>
          </Blank>
        ) : (
          <Card>
            {active ? (
              <>
                <Notice title="This service already has an active scenario">
                  {active.name} is active on {active.service}. Deactivate it
                  before activating {requested.name}.
                </Notice>
                <div className="split">
                  <div className="inset">
                    <span>Current scenario</span>
                    <strong className="mono">{active.name}</strong>
                    <Badge tone="active">Active</Badge>
                  </div>
                  <div className="inset">
                    <span>Requested scenario</span>
                    <strong className="mono">{requested.name}</strong>
                    <Badge>Inactive</Badge>
                  </div>
                </div>
              </>
            ) : (
              <p>
                {requested.enabled
                  ? "This scenario is already active."
                  : "This service is ready for activation."}
              </p>
            )}
            {operation}
            <div className="between">
              <Link className="button secondary" to="/scenarios">
                Back to scenarios
              </Link>
              {active ? (
                <Link className="button primary" to={scenarioPath(active.name)}>
                  Review active scenario
                </Link>
              ) : (
                !requested.enabled && (
                  <Button
                    tone="primary"
                    disabled={
                      write.busy || write.issue?.stale || write.issue?.conflict
                    }
                    onClick={() => toggle(requested)}
                  >
                    Activate
                  </Button>
                )
              )}
            </div>
          </Card>
        )}
      </>
    );

  return (
    <>
      <Heading
        title="Scenarios"
        note="Activation changes live traffic. Resilience tests activate rules privately."
      >
        {services.length ? (
          <Link className="button primary" to="/scenarios/create/new">
            New scenario
          </Link>
        ) : (
          <Link className="button primary" to="/services/create/new">
            Add a service first
          </Link>
        )}
      </Heading>
      {operation}
      {!scenarios.length ? (
        <Blank>No scenarios are configured.</Blank>
      ) : (
        <Pager
          items={scenarios}
          label="scenarios"
          render={(visible) => (
            <Table
              label="Scenario catalog"
              className="scenario-table"
              headings={["Scenario", "Live state", "Rules", "Seed", ""]}
            >
              {visible.map((scenario) => (
                <tr key={scenario.name}>
                  <td>
                    <strong className="mono wrap">{scenario.name}</strong>
                  </td>
                  <td>
                    <Badge tone={scenario.enabled ? "active" : "neutral"}>
                      {scenario.enabled ? "Active" : "Inactive"} on{" "}
                      {scenario.service}
                    </Badge>
                  </td>
                  <td>
                    <div className="badges">
                      {scenario.rules.slice(0, 3).map((rule, index) => (
                        <Badge tone="fault" key={index}>
                          {faultSummary(rule.fault)}
                        </Badge>
                      ))}
                    </div>
                    <span className="small muted">
                      {scenario.rules.length}{" "}
                      {scenario.rules.length === 1 ? "rule" : "rules"}
                    </span>
                  </td>
                  <td>
                    <span className="compact-label">Seed </span>
                    <span className="mono">{scenario.seed ?? "—"}</span>
                  </td>
                  <td>
                    <div className="actions row-actions">
                      <Link
                        to={scenarioPath(scenario.name)}
                        aria-label={"Edit scenario " + scenario.name}
                      >
                        Edit scenario
                      </Link>
                      <Button
                        disabled={
                          write.busy ||
                          write.issue?.stale ||
                          write.issue?.conflict
                        }
                        onClick={() => toggle(scenario)}
                        aria-label={
                          (scenario.enabled ? "Deactivate " : "Activate ") +
                          scenario.name
                        }
                      >
                        {scenario.enabled ? "Deactivate" : "Activate"}
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </Table>
          )}
        />
      )}
    </>
  );
}

const defaultRule: Rule = {
  fault: { type: "http_error", status: 503, probability: 1 },
};

const presets: { name: string; note: string; fault: Fault }[] = [
  { name: "Service outage", note: "Return HTTP 503", fault: defaultRule.fault },
  {
    name: "Slow dependency",
    note: "Delay forwarding by 2s",
    fault: { type: "latency", duration: "2s", probability: 1 },
  },
  {
    name: "Rate limit",
    note: "HTTP 429 · Retry-After 7s",
    fault: { type: "rate_limit", retry_after: 7, probability: 1 },
  },
  {
    name: "Malformed JSON",
    note: "Return invalid JSON",
    fault: { type: "malformed_json", probability: 1 },
  },
];

function newFault(type: Fault["type"], probability: number): Fault {
  switch (type) {
    case "http_error":
      return { type, probability, status: 503 };
    case "latency":
      return { type, probability, duration: "250ms" };
    case "rate_limit":
      return { type, probability, retry_after: 1 };
    case "response_replacement":
      return { type, probability, status: 200 };
    case "malformed_json":
      return { type, probability };
  }
}

function RuleEditor({
  value,
  change,
  index,
  length,
  move,
  remove,
  disabled,
}: {
  value: Rule;
  change: (value: Rule) => void;
  index: number;
  length: number;
  move: (offset: number) => void;
  remove: () => void;
  disabled: boolean;
}) {
  const fault = value.fault;
  const update = (replacement: Fault) =>
    change({ ...value, fault: replacement });
  const id = useId();
  return (
    <Card className="rule">
      <div className="between">
        <h3>Rule {index + 1}</h3>
        <div className="actions">
          {index > 0 && (
            <Button onClick={() => move(-1)} disabled={disabled}>
              Move up
            </Button>
          )}
          {index < length - 1 && (
            <Button onClick={() => move(1)} disabled={disabled}>
              Move down
            </Button>
          )}
          <Button
            tone="text-button"
            onClick={remove}
            disabled={disabled || length <= 1}
          >
            Remove
          </Button>
        </div>
      </div>
      <p className="wrap">
        Match {value.match?.method || "any method"} on{" "}
        {value.match?.path ? <code>{value.match.path}</code> : "any path"}.
      </p>
      <fieldset className="rule-grid" disabled={disabled}>
        <Field label="Method">
          <input
            className="mono"
            list={id}
            placeholder="Any method"
            maxLength={32}
            value={value.match?.method ?? ""}
            onChange={(event) =>
              change({
                ...value,
                match: { ...value.match, method: event.target.value },
              })
            }
          />
          <datalist id={id}>
            {["GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"].map(
              (method) => (
                <option key={method} value={method} />
              ),
            )}
          </datalist>
        </Field>
        <Field label="Service-relative path">
          <input
            className="mono"
            value={value.match?.path ?? ""}
            placeholder="Any path"
            onChange={(event) =>
              change({
                ...value,
                match: { ...value.match, path: event.target.value },
              })
            }
          />
        </Field>
        <Field label="Fault type">
          <select
            value={fault.type}
            onChange={(event) =>
              update(
                newFault(
                  event.target.value as Fault["type"],
                  fault.probability ?? 1,
                ),
              )
            }
          >
            {Object.entries(faultNames).map(([type, name]) => (
              <option value={type} key={type}>
                {name}
              </option>
            ))}
          </select>
        </Field>
        {fault.type === "latency" && (
          <Field label="Delay">
            <input
              className="mono"
              required
              placeholder="250ms"
              value={fault.duration}
              onChange={(event) =>
                update({ ...fault, duration: event.target.value })
              }
            />
          </Field>
        )}
        {(fault.type === "http_error" ||
          fault.type === "response_replacement") && (
          <Field label="Status code">
            <input
              className="mono"
              type="number"
              min={fault.type === "http_error" ? 400 : 200}
              max={599}
              step="1"
              required
              value={Number.isNaN(fault.status) ? "" : fault.status}
              onChange={(event) =>
                update({ ...fault, status: event.currentTarget.valueAsNumber })
              }
            />
          </Field>
        )}
        {fault.type === "rate_limit" && (
          <Field label="Retry-After (seconds)">
            <input
              className="mono"
              type="number"
              min="0"
              max="86400"
              step="1"
              value={fault.retry_after ?? ""}
              placeholder="1"
              onChange={(event) =>
                update({
                  ...fault,
                  retry_after:
                    event.currentTarget.value === ""
                      ? undefined
                      : event.currentTarget.valueAsNumber,
                })
              }
            />
          </Field>
        )}
        <Field label="Probability (%)">
          <input
            className="mono"
            type="number"
            min="0"
            max="100"
            step="any"
            required
            value={
              Number.isNaN(fault.probability)
                ? ""
                : Number(((fault.probability ?? 1) * 100).toPrecision(15))
            }
            onChange={(event) =>
              update({
                ...fault,
                probability: event.currentTarget.valueAsNumber / 100,
              })
            }
          />
        </Field>
        {fault.type === "response_replacement" && (
          <>
            <Field label="Content type">
              <input
                className="mono"
                maxLength={256}
                value={fault.content_type ?? ""}
                placeholder="text/plain"
                onChange={(event) =>
                  update({ ...fault, content_type: event.target.value })
                }
              />
            </Field>
            <label className="field full-width">
              Synthetic body
              <textarea
                className="mono"
                rows={3}
                value={fault.body ?? ""}
                onChange={(event) =>
                  update({ ...fault, body: event.target.value })
                }
              />
            </label>
          </>
        )}
      </fieldset>
      <p>
        {fault.type === "latency"
          ? "Wait before forwarding. A caller may time out during the delay."
          : "Return a synthetic response without contacting the upstream."}
        {fault.type === "rate_limit" &&
          " Retry-After suggests a delay. A 429 alone cannot prove retry timing or backoff."}
      </p>
    </Card>
  );
}

export function ScenarioEditor({
  client,
  catalog,
  refresh,
  scenario,
}: ControlProps & { scenario?: Scenario }) {
  const [draft, setDraft] = useState<Scenario>(
    scenario ?? {
      name: "",
      service: catalog.config.services[0]?.name ?? "",
      enabled: false,
      rules: [defaultRule],
    },
  );
  const next = useRef(draft.rules.length);
  const [rules, setRules] = useState(() =>
    draft.rules.map((value, index) => ({ index, value })),
  );
  const [etag, setETag] = useState(catalog.etag);
  const [confirmation, setConfirmation] = useState<"delete" | "deactivate">();
  const write = useWrite(refresh);
  const path = scenario ? scenarioPath(scenario.name) : "/scenarios";
  const removed = Boolean(
    scenario &&
    !catalog.config.scenarios.some((value) => value.name === scenario.name),
  );
  function submit(event: FormEvent) {
    event.preventDefault();
    const value = {
      ...draft,
      seed: draft.seed || undefined,
      rules: rules.map((rule) => rule.value),
    };
    void write.run(
      () => client.json<Scenario>(path, scenario ? "PUT" : "POST", value, etag),
      () => go("/scenarios"),
    );
  }
  function move(index: number, offset: number) {
    const ordered = [...rules];
    const [item] = ordered.splice(index, 1);
    ordered.splice(index + offset, 0, item);
    setRules(ordered);
  }
  return (
    <>
      <Heading
        title={scenario ? "Edit scenario" : "New scenario"}
        note={"Scenarios / " + (scenario?.name ?? "new failure scenario")}
      />
      {catalog.config.services.length === 0 && (
        <Notice title="A target service is required">
          <Link to="/services/create/new">Add a service</Link> before saving
          this scenario.
        </Notice>
      )}
      {removed && (
        <Notice title="This scenario was deleted">
          Your draft is still available to copy.
        </Notice>
      )}
      <form className="stack" onSubmit={submit}>
        {!scenario && (
          <Card title="Start with a fault">
            <p>
              Set the first rule’s fault and parameters. Matching, probability
              and other rules stay as you set them.
            </p>
            <div className="author-options presets">
              {presets.map(({ name, note, fault }) => (
                <button
                  key={name}
                  type="button"
                  disabled={write.busy}
                  aria-pressed={Object.entries(fault).every(
                    ([key, value]) =>
                      key === "probability" ||
                      Reflect.get(rules[0].value.fault, key) === value,
                  )}
                  onClick={() =>
                    setRules(
                      rules.map((item, index) =>
                        index
                          ? item
                          : {
                              ...item,
                              value: {
                                ...item.value,
                                fault: {
                                  ...fault,
                                  probability: item.value.fault.probability,
                                },
                              },
                            },
                      ),
                    )
                  }
                >
                  <strong>{name}</strong>
                  <span>{note}</span>
                </button>
              ))}
            </div>
          </Card>
        )}
        <Card>
          <div className="between">
            <h2>Scenario settings</h2>
            {scenario && (
              <Badge tone={scenario.enabled ? "active" : "neutral"}>
                {scenario.enabled ? "Active" : "Inactive"}
              </Badge>
            )}
          </div>
          <fieldset className="field-grid three" disabled={write.busy}>
            <Field label="Scenario ID">
              <input
                className="mono"
                value={draft.name}
                required
                pattern="[a-z][a-z0-9_\\-]{0,62}"
                maxLength={63}
                readOnly={Boolean(scenario)}
                onChange={(event) =>
                  setDraft({ ...draft, name: event.target.value })
                }
              />
            </Field>
            <Field label="Target service">
              <select
                required
                value={draft.service}
                onChange={(event) =>
                  setDraft({ ...draft, service: event.target.value })
                }
              >
                <option value="">Choose a service</option>
                {draft.service &&
                  !catalog.config.services.some(
                    (service) => service.name === draft.service,
                  ) && (
                    <option value={draft.service} disabled>
                      {draft.service} (removed)
                    </option>
                  )}
                {catalog.config.services.map((service) => (
                  <option value={service.name} key={service.name}>
                    {service.name}
                  </option>
                ))}
              </select>
            </Field>
            <Field label="Seed">
              <input
                className="mono"
                value={draft.seed ?? ""}
                pattern="-?[0-9]+"
                maxLength={20}
                placeholder="Optional"
                onChange={(event) =>
                  setDraft({ ...draft, seed: event.target.value })
                }
              />
            </Field>
          </fieldset>
          <p>
            {draft.enabled
              ? "Saving changes this active scenario for new live requests."
              : "Saved inactive. Activate from Scenarios to affect live traffic, or select it in a test for an isolated run."}
          </p>
          <details>
            <summary>How does a seed work?</summary>
            <p>
              A seed repeats probability choices for the same ordered inputs
              from a fresh start. Concurrent calls may arrive in a different
              order.
            </p>
          </details>
        </Card>
        <div className="between">
          <div>
            <h2>Rules</h2>
            <p>
              Use an exact service-relative path or leave it blank for any path.
              The first match controls probability. A miss skips later rules.
            </p>
          </div>
          <Button
            disabled={rules.length >= 256 || write.busy}
            onClick={() =>
              setRules([
                ...rules,
                { index: next.current++, value: defaultRule },
              ])
            }
          >
            Add rule
          </Button>
        </div>
        {rules.map((rule, index) => (
          <RuleEditor
            key={rule.index}
            value={rule.value}
            index={index}
            length={rules.length}
            change={(value) =>
              setRules(
                rules.map((item) =>
                  item.index === rule.index ? { ...item, value } : item,
                ),
              )
            }
            move={(offset) => move(index, offset)}
            remove={() =>
              setRules(rules.filter((item) => item.index !== rule.index))
            }
            disabled={write.busy}
          />
        ))}

        <RevisionReview
          issue={write.issue}
          refresh={refresh}
          kind="scenario"
          id={scenario?.name}
          onRebase={(latest) => {
            setETag(latest.etag);
            setDraft((old) => ({
              ...old,
              enabled: Boolean(
                scenario &&
                latest.config.scenarios.find((item) => item.name === old.name)
                  ?.enabled,
              ),
            }));
            write.clear();
          }}
        />
        <div className="between author-footer scenario-footer">
          {scenario ? (
            <small className="mono muted">
              Editing revision {revisionNumber(etag)}
            </small>
          ) : (
            <Badge>Creates as inactive</Badge>
          )}
          <div className="actions">
            <Link className="button secondary" to="/scenarios">
              Cancel
            </Link>
            <Button
              tone="primary"
              type="submit"
              disabled={
                write.busy ||
                write.issue?.stale ||
                removed ||
                !catalog.config.services.length
              }
            >
              {write.busy
                ? "Saving…"
                : scenario
                  ? "Save changes"
                  : "Create scenario"}
            </Button>
          </div>
        </div>
        {scenario && !removed && (
          <Card title="Scenario actions">
            <p>
              {scenario.enabled
                ? "Stop injecting faults for new requests, or delete this scenario."
                : "Delete this saved scenario and its rules."}
            </p>
            <div className="actions">
              {scenario.enabled && (
                <Button
                  onClick={() => setConfirmation("deactivate")}
                  disabled={write.busy || write.issue?.stale}
                >
                  Deactivate
                </Button>
              )}
              <Button
                tone="danger"
                onClick={() => setConfirmation("delete")}
                disabled={write.busy || write.issue?.stale}
              >
                Delete scenario
              </Button>
            </div>
          </Card>
        )}
      </form>
      {confirmation && (
        <Confirm
          title={
            confirmation === "delete"
              ? "Delete this scenario?"
              : "Deactivate this scenario?"
          }
          note={
            confirmation === "delete"
              ? "The saved rules and activation state will be removed."
              : "New requests will stop using this scenario. Unsaved changes in this editor will be discarded."
          }
          label={confirmation === "delete" ? "Delete scenario" : "Deactivate"}
          close={() => setConfirmation(undefined)}
          apply={() => {
            setConfirmation(undefined);
            void write.run(
              () =>
                confirmation === "delete"
                  ? client.mutate(path, "DELETE", etag)
                  : client.mutate(path + "/deactivate", "POST", etag),
              () => go("/scenarios"),
            );
          }}
        />
      )}
    </>
  );
}

export function ExistingServiceEditor({
  id,
  ...control
}: ControlProps & { id: string }) {
  const current = control.catalog.config.services.find(
    (service) => service.name === id,
  );
  const [initial] = useState(current);
  return current || initial ? (
    <ServiceEditor {...control} service={current ?? initial} />
  ) : (
    <Blank>
      This service is unavailable. <Link to="/services">Back to services</Link>
    </Blank>
  );
}

export function ExistingScenarioEditor({
  id,
  ...control
}: ControlProps & { id: string }) {
  const current = control.catalog.config.scenarios.find(
    (scenario) => scenario.name === id,
  );
  const [initial] = useState(current);
  return current || initial ? (
    <ScenarioEditor {...control} scenario={current ?? initial} />
  ) : (
    <Blank>
      This scenario is unavailable.{" "}
      <Link to="/scenarios">Back to scenarios</Link>
    </Blank>
  );
}
