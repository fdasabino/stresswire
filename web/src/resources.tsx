import { useId, useRef, useState } from "react";
import type { FormEvent } from "react";
import { APIError, message } from "./api";
import type { Client, Fault, Rule, Scenario, Service } from "./api";
import type { Catalog } from "./state";
import {
  Badge, Blank, Button, Card, Confirm, faultNames, faultSummary, Field, go, Heading, Link, Notice,
  Pager, revisionNumber, Rows, scenarioPath, servicePath, Table,
} from "./ui";

export type ControlProps = { client: Client; catalog: Catalog; refresh: () => Promise<Catalog> };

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
      setIssue({ message: "The change was committed. Reload to see the current catalog.", stale: false, conflict: false });
    }
    working.current = false;
    setBusy(false);
    done?.();
  }
  return { busy, issue, run, clear: () => setIssue(undefined) };
}

function Failure({ issue }: { issue?: Issue }) {
  if (!issue) return null;
  return <Notice tone={issue.stale || issue.conflict ? "warning" : "error"}
    title={issue.stale ? "Configuration revision changed" : issue.conflict ? "Configuration conflict" : "Request failed"}>
    {issue.message}
  </Notice>;
}

function RevisionReview({ issue, refresh, kind, id, onRebase }: {
  issue?: Issue; refresh: ControlProps["refresh"]; kind: "service" | "scenario"; id?: string;
  onRebase: (latest: Catalog) => void;
}) {
  const [latest, setLatest] = useState<Catalog>();
  const [error, setError] = useState("");
  const [reading, setReading] = useState(false);
  if (!issue?.stale) return <Failure issue={issue} />;
  const record = latest && id
    ? (kind === "service" ? latest.config.services : latest.config.scenarios).find(value => value.name === id)
    : undefined;
  async function review() {
    setReading(true);
    setError("");
    try { setLatest(await refresh()); }
    catch (error) { setError(message(error)); }
    finally { setReading(false); }
  }
  return <div className="stack-sm">
    <Notice title="Configuration revision changed">Your draft is still here. Review the current {kind} before retrying.</Notice>
    <div><Button onClick={() => void review()} disabled={reading}>{reading ? "Loading latest…" : "Review latest"}</Button></div>
    {error && <Notice title="Could not load configuration" tone="error">{error}</Notice>}
    {latest && <Card title={"Revision " + revisionNumber(latest.etag)}>
      {record ? <pre className="code">{JSON.stringify(record, null, 2)}</pre> :
        <p>{id ? "This resource was deleted. Copy any draft values you need before leaving." : "Review your draft against the latest catalog before retrying creation."}</p>}
      {(!id || record) && <Button onClick={() => { onRebase(latest); setLatest(undefined); }}>Keep draft on this revision</Button>}
    </Card>}
  </div>;
}

export function Services({ catalog }: { catalog: Catalog }) {
  const { services, scenarios } = catalog.config;
  const active = new Map(scenarios.filter(scenario => scenario.enabled).map(scenario => [scenario.service, scenario.name]));
  return <>
    <Heading title="Services" note="Manage the HTTP dependencies routed through Stresswire.">
      <Link to="/services/create/new" className="button primary">Add service</Link>
    </Heading>
    {!services.length ? <Blank>No services are configured. Add a service to route requests through Stresswire.</Blank> :
      <Pager items={services} label="services" render={visible =>
        <Table label="Service catalog" headings={["Service", "Route", "Upstream", "Timeout", "Active scenario", ""]}>
          {visible.map(service => <tr key={service.name}>
            <td className="mono strong">{service.name}</td><td className="mono">{service.route}</td>
            <td className="mono wrap">{service.upstream}</td><td className="mono">{service.timeout ?? "10s"}</td>
            <td><Badge tone={active.has(service.name) ? "active" : "neutral"}>{active.get(service.name) ?? "None"}</Badge></td>
            <td><Link to={servicePath(service.name)} aria-label={"Open " + service.name}>Open</Link></td>
          </tr>)}
        </Table>} />}
  </>;
}

export function ServiceDetails({ client, catalog, refresh, service }: ControlProps & { service: Service }) {
  const linked = catalog.config.scenarios.filter(scenario => scenario.service === service.name);
  const [confirmed, setConfirmed] = useState<string>();
  const write = useWrite(refresh);
  const path = servicePath(service.name);
  const [refreshing, setRefreshing] = useState(false);
  const [reviewError, setReviewError] = useState("");
  async function review() {
    setRefreshing(true);
    try { await refresh(); write.clear(); setReviewError(""); }
    catch (error) { setReviewError(message(error)); }
    finally { setRefreshing(false); }
  }
  return <>
    <Heading title={service.name} note={"Services / " + service.name}><Link to={path + "/edit"} className="button primary">Edit service</Link></Heading>
    <Card title="Destination"><Rows values={[
      ["Route", service.route], ["Upstream", service.upstream], ["Upstream timeout", service.timeout ?? "10s"],
    ]} /></Card>
    <section className="stack-sm"><div className="between"><h2>Referencing scenarios</h2>
      <Link className="button secondary" to={"/traffic/service/" + encodeURIComponent(service.name)}>View recent traffic</Link></div>
    {linked.length ? <Table label="Referencing scenarios" headings={["Scenario", "State", "Rules", ""]}>
      {linked.map(scenario => <tr key={scenario.name}><td className="mono">{scenario.name}</td>
        <td><Badge tone={scenario.enabled ? "active" : "neutral"}>{scenario.enabled ? "Active" : "Inactive"}</Badge></td>
        <td className="mono">{scenario.rules.length}</td><td><Link to={scenarioPath(scenario.name)}>Open scenario</Link></td></tr>)}
    </Table> : <Blank>No scenarios reference this service.</Blank>}
    </section>
    <Card title="Delete service">
      <p>{linked.length ? "Move or remove the referencing scenarios first. Inactive scenarios also prevent deletion." :
        "Deleting this service removes its proxy route for new requests."}</p>
      <Failure issue={write.issue} />
      {reviewError && <Notice title="Could not refresh" tone="error">{reviewError}</Notice>}
      {write.issue?.stale || write.issue?.conflict ? <Button disabled={refreshing} onClick={() => void review()}>Review latest</Button> :
        <Button tone="danger" disabled={linked.length > 0 || write.busy} onClick={() => setConfirmed(catalog.etag)}>Delete service</Button>}
    </Card>
    {confirmed && <Confirm title="Delete this service?" note={"Remove " + service.name + " and its proxy route."}
      label="Delete service" close={() => setConfirmed(undefined)} apply={() => {
        setConfirmed(undefined);
        void write.run(() => client.mutate(path, "DELETE", confirmed), () => go("/services"));
      }} />}
  </>;
}

export function ServiceEditor({ client, catalog, refresh, service }: ControlProps & { service?: Service }) {
  const [draft, setDraft] = useState<Service>(service ?? { name: "", route: "", upstream: "", timeout: "" });
  const [etag, setETag] = useState(catalog.etag);
  const write = useWrite(refresh);
  const path = service ? servicePath(service.name) : "/services";
  const removed = Boolean(service && !catalog.config.services.some(value => value.name === service.name));

  const input = (field: keyof Service) => ({
    value: draft[field] ?? "", onChange: (event: FormEvent<HTMLInputElement>) => {
      const value = event.currentTarget.value;
      setDraft(old => ({ ...old, [field]: value }));
    },
  });
  function submit(event: FormEvent) {
    event.preventDefault();
    const value = { ...draft, timeout: draft.timeout || undefined };
    void write.run(() => client.json<Service>(path, service ? "PUT" : "POST", value, etag),
      () => go(service ? path : "/services"));
  }
  return <>
    <Heading title={service ? "Edit service" : "Add service"} note={"Services / " + (service?.name ?? "new dependency")} />
    <form className="stack" onSubmit={submit}>
      <Card title="Upstream service">
        {removed && <Notice title="This service was deleted">Your draft is still available to copy.</Notice>}
        <fieldset className="field-grid" disabled={write.busy}>
          <Field label="Service ID" hint={service ? "Existing service IDs are fixed." : "Start with a lowercase letter. Use lowercase letters, digits, hyphens or underscores."}>
            <input className="mono" {...input("name")} required pattern="[a-z][a-z0-9_\\-]{0,62}" readOnly={Boolean(service)} maxLength={63} />
          </Field>
          <Field label="Proxy route" hint="Use a unique route starting with /.">
            <input className="mono" {...input("route")} placeholder="/inventory" required maxLength={256} />
          </Field>
          <Field label="Upstream URL" hint="Use an explicit HTTP or HTTPS URL.">
            <input className="mono" type="url" {...input("upstream")} placeholder="https://inventory.example.test/v1" required />
          </Field>
          <Field label="Timeout" hint="Optional. The default is 10s.">
            <input className="mono" {...input("timeout")} placeholder="3s" />
          </Field>
        </fieldset>
        <RevisionReview issue={write.issue} refresh={refresh} kind="service" id={service?.name}
          onRebase={latest => { setETag(latest.etag); write.clear(); }} />
        <div className="between"><small className="mono muted">Editing revision {revisionNumber(etag)}</small>
          <div className="actions"><Link className="button secondary" to={path}>Cancel</Link>
            <Button tone="primary" type="submit" disabled={write.busy || write.issue?.stale || removed}>{write.busy ? "Saving…" : service ? "Save changes" : "Create service"}</Button>
          </div></div>
      </Card>
    </form>
  </>;
}

export function Scenarios({ client, catalog, refresh, chosen }: ControlProps & { chosen?: string }) {
  const { scenarios, services } = catalog.config;
  const write = useWrite(refresh);
  const requested = scenarios.find(scenario => scenario.name === chosen);
  const active = requested && !requested.enabled ? scenarios.find(scenario => scenario.service === requested.service && scenario.enabled) : undefined;
  const [retrying, setRetrying] = useState(false);
  const [retryError, setRetryError] = useState("");
  async function review() {
    setRetrying(true);
    try { await refresh(); write.clear(); setRetryError(""); }
    catch (error) { setRetryError(message(error)); }
    finally { setRetrying(false); }
  }

  function toggle(scenario: Scenario) {
    const current = scenarios.find(other => other.service === scenario.service && other.enabled);
    if (!scenario.enabled && current && current.name !== scenario.name) {
      go(scenarioPath(scenario.name) + "/activate");
      return;
    }
    const action = scenario.enabled ? "deactivate" : "activate";
    void write.run(() => client.mutate(scenarioPath(scenario.name) + "/" + action, "POST", catalog.etag),
      () => { if (chosen) go("/scenarios"); });
  }

  const operation = <><Failure issue={write.issue} />
    {retryError && <Notice title="Could not refresh" tone="error">{retryError}</Notice>}
    {(write.issue?.stale || write.issue?.conflict) && <div>
      <Button onClick={() => void review()} disabled={retrying}>Review latest</Button>
    </div>}</>;

  if (chosen) return <>
    <Heading title="Activate scenario" note={"Scenarios / " + chosen} />
    {!requested ? <Blank>This scenario is unavailable. <Link to="/scenarios">Back to scenarios</Link></Blank> :
      <Card>
        {active ? <>
          <Notice title="This service already has an active scenario">
            {active.name} is active on {active.service}. Deactivate it before activating {requested.name}.
          </Notice>
          <div className="split">
            <div className="inset"><span>Current scenario</span><strong className="mono">{active.name}</strong><Badge tone="active">Active</Badge></div>
            <div className="inset"><span>Requested scenario</span><strong className="mono">{requested.name}</strong><Badge>Inactive</Badge></div>
          </div>
        </> : <p>{requested.enabled ? "This scenario is already active." : "This service is ready for activation."}</p>}
        {operation}
        <div className="between"><Link className="button secondary" to="/scenarios">Back to scenarios</Link>
          {active ? <Link className="button primary" to={scenarioPath(active.name)}>Review active scenario</Link> :
            !requested.enabled && <Button tone="primary" disabled={write.busy || write.issue?.stale || write.issue?.conflict} onClick={() => toggle(requested)}>Activate</Button>}
        </div>
      </Card>}
  </>;

  return <>
    <Heading title="Scenarios" note="Saved fault rules and activation for each service.">
      {services.length ? <Link className="button primary" to="/scenarios/create/new">New scenario</Link> :
        <Link className="button secondary" to="/services/create/new">Add a service first</Link>}
    </Heading>
    {operation}
    {!scenarios.length ? <Blank>No scenarios are configured.</Blank> :
      <Pager items={scenarios} label="scenarios" render={visible => <>
        <Table label="Scenario catalog" headings={["Scenario", "Service", "State", "Rule count", "Seed", ""]}>
          {visible.map(scenario => <tr key={scenario.name}><td className="mono strong">{scenario.name}</td>
            <td className="mono">{scenario.service}</td><td><Badge tone={scenario.enabled ? "active" : "neutral"}>{scenario.enabled ? "Active" : "Inactive"}</Badge></td>
            <td className="mono">{scenario.rules.length}</td><td className="mono">{scenario.seed ?? "—"}</td>
            <td><Link to={scenarioPath(scenario.name)} aria-label={"Edit scenario " + scenario.name}>Edit scenario</Link></td></tr>)}
        </Table>
        <div className="split">
          {visible.map(scenario => <Card title={scenario.name} key={scenario.name}>
            <p>{scenario.enabled ? "Active" : "Inactive"} on {scenario.service}</p>
            <div className="badges">{scenario.rules.slice(0, 3).map((rule, index) => <Badge tone="fault" key={index}>{faultSummary(rule.fault)}</Badge>)}
              {scenario.rules.length > 3 && <Badge>+{scenario.rules.length - 3} rules</Badge>}</div>
            <Button tone={scenario.enabled ? "secondary" : "primary"} disabled={write.busy || write.issue?.stale || write.issue?.conflict}
              onClick={() => toggle(scenario)} aria-label={(scenario.enabled ? "Deactivate " : "Activate ") + scenario.name}>
              {scenario.enabled ? "Deactivate" : "Activate"}
            </Button>
          </Card>)}
        </div>
      </>} />}
  </>;
}

const defaultRule: Rule = { fault: { type: "http_error", status: 503, probability: 1 } };

function newFault(type: Fault["type"], probability: number): Fault {
  switch (type) {
    case "http_error": return { type, probability, status: 503 };
    case "latency": return { type, probability, duration: "250ms" };
    case "rate_limit": return { type, probability, retry_after: 1 };
    case "response_replacement": return { type, probability, status: 200 };
    case "malformed_json": return { type, probability };
  }
}

function RuleEditor({ value, change, index, length, move, remove, disabled }: {
  value: Rule; change: (value: Rule) => void; index: number; length: number;
  move: (offset: number) => void; remove: () => void; disabled: boolean;
}) {
  const fault = value.fault;
  const update = (replacement: Fault) => change({ ...value, fault: replacement });
  const id = useId();
  return <Card className="rule">
    <div className="between"><h3>Rule {index + 1}</h3>
      <div className="actions">
        {index > 0 && <Button onClick={() => move(-1)} disabled={disabled}>Move up</Button>}
        {index < length - 1 && <Button onClick={() => move(1)} disabled={disabled}>Move down</Button>}
        <Button tone="text-button" onClick={remove} disabled={disabled || length <= 1}>Remove</Button>
      </div>
    </div>
    <fieldset className="rule-grid" disabled={disabled}>
      <Field label="Method">
        <input className="mono" list={id} placeholder="Any method" maxLength={32} value={value.match?.method ?? ""}
          onChange={event => change({ ...value, match: { ...value.match, method: event.target.value } })} />
        <datalist id={id}>{["GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"].map(method => <option key={method} value={method} />)}</datalist>
      </Field>
      <Field label="Service-relative path"><input className="mono" value={value.match?.path ?? ""} placeholder="Any path"
        onChange={event => change({ ...value, match: { ...value.match, path: event.target.value } })} /></Field>
      <Field label="Fault type"><select value={fault.type} onChange={event => update(newFault(event.target.value as Fault["type"], fault.probability ?? 1))}>
        {Object.entries(faultNames).map(([type, name]) => <option value={type} key={type}>{name}</option>)}
      </select></Field>
      {fault.type === "latency" && <Field label="Delay"><input className="mono" required placeholder="250ms" value={fault.duration}
        onChange={event => update({ ...fault, duration: event.target.value })} /></Field>}
      {(fault.type === "http_error" || fault.type === "response_replacement") && <Field label="Status code">
        <input className="mono" type="number" min={fault.type === "http_error" ? 400 : 200} max={599} step="1" required value={Number.isNaN(fault.status) ? "" : fault.status}
          onChange={event => update({ ...fault, status: event.currentTarget.valueAsNumber })} />
      </Field>}
      {fault.type === "rate_limit" && <Field label="Retry-After (seconds)">
        <input className="mono" type="number" min="0" max="86400" step="1" value={fault.retry_after ?? ""} placeholder="1"
          onChange={event => update({ ...fault, retry_after: event.currentTarget.value === "" ? undefined : event.currentTarget.valueAsNumber })} />
      </Field>}
      <Field label="Probability (%)">
        <input className="mono" type="number" min="0" max="100" step="any" required
          value={Number.isNaN(fault.probability) ? "" : Number(((fault.probability ?? 1) * 100).toPrecision(15))}
          onChange={event => update({ ...fault, probability: event.currentTarget.valueAsNumber / 100 })} />
      </Field>
      {fault.type === "response_replacement" && <>
        <Field label="Content type"><input className="mono" maxLength={256} value={fault.content_type ?? ""} placeholder="text/plain"
          onChange={event => update({ ...fault, content_type: event.target.value })} /></Field>
        <label className="field full-width">Synthetic body<textarea className="mono" rows={3} value={fault.body ?? ""}
          onChange={event => update({ ...fault, body: event.target.value })} /></label>
      </>}
    </fieldset>
  </Card>;
}

export function ScenarioEditor({ client, catalog, refresh, scenario }: ControlProps & { scenario?: Scenario }) {
  const [draft, setDraft] = useState<Scenario>(scenario ?? {
    name: "", service: catalog.config.services[0]?.name ?? "", enabled: false, rules: [defaultRule],
  });
  const next = useRef(draft.rules.length);
  const [rules, setRules] = useState(() => draft.rules.map((value, index) => ({ index, value })));
  const [etag, setETag] = useState(catalog.etag);
  const [confirmation, setConfirmation] = useState<"delete" | "deactivate">();
  const write = useWrite(refresh);
  const path = scenario ? scenarioPath(scenario.name) : "/scenarios";
  const removed = Boolean(scenario && !catalog.config.scenarios.some(value => value.name === scenario.name));
  function submit(event: FormEvent) {
    event.preventDefault();
    const value = { ...draft, seed: draft.seed || undefined, rules: rules.map(rule => rule.value) };
    void write.run(() => client.json<Scenario>(path, scenario ? "PUT" : "POST", value, etag), () => go("/scenarios"));
  }
  function move(index: number, offset: number) {
    const ordered = [...rules];
    const [item] = ordered.splice(index, 1);
    ordered.splice(index + offset, 0, item);
    setRules(ordered);
  }
  return <>
    <Heading title={scenario ? "Edit scenario" : "New scenario"} note={"Scenarios / " + (scenario?.name ?? "new failure scenario")} />
    {catalog.config.services.length === 0 && <Notice title="A target service is required"><Link to="/services/create/new">Add a service</Link> before saving this scenario.</Notice>}
    {removed && <Notice title="This scenario was deleted">Your draft is still available to copy.</Notice>}
    <form className="stack" onSubmit={submit}>
      <Card><div className="between"><h2>Scenario settings</h2>
        {scenario && <Badge tone={scenario.enabled ? "active" : "neutral"}>{scenario.enabled ? "Active" : "Inactive"}</Badge>}
      </div>
        <fieldset className="field-grid three" disabled={write.busy}>
          <Field label="Scenario ID"><input className="mono" value={draft.name} required pattern="[a-z][a-z0-9_\\-]{0,62}" maxLength={63}
            readOnly={Boolean(scenario)} onChange={event => setDraft({ ...draft, name: event.target.value })} /></Field>
          <Field label="Target service"><select required value={draft.service} onChange={event => setDraft({ ...draft, service: event.target.value })}>
            <option value="">Choose a service</option>
            {draft.service && !catalog.config.services.some(service => service.name === draft.service) && <option value={draft.service} disabled>{draft.service} (removed)</option>}
            {catalog.config.services.map(service => <option value={service.name} key={service.name}>{service.name}</option>)}
          </select></Field>
          <Field label="Seed"><input className="mono" value={draft.seed ?? ""} pattern="-?[0-9]+" maxLength={20} placeholder="Optional"
            onChange={event => setDraft({ ...draft, seed: event.target.value })} /></Field>
        </fieldset>
      </Card>
      <div className="between"><div><h2>Rules</h2><p>The first matching rule controls injection. If its probability check misses, the request proceeds upstream.</p></div>
        <Button disabled={rules.length >= 256 || write.busy} onClick={() => setRules([...rules, { index: next.current++, value: defaultRule }])}>Add rule</Button>
      </div>
      {rules.map((rule, index) => <RuleEditor key={rule.index} value={rule.value} index={index} length={rules.length}
        change={value => setRules(rules.map(item => item.index === rule.index ? { ...item, value } : item))}
        move={offset => move(index, offset)} remove={() => setRules(rules.filter(item => item.index !== rule.index))} disabled={write.busy} />)}
      <small className="muted">Leave method or path blank to match any value. Match paths are exact within the service.</small>
      <RevisionReview issue={write.issue} refresh={refresh} kind="scenario" id={scenario?.name}
        onRebase={latest => {
          setETag(latest.etag);
          setDraft(old => ({ ...old, enabled: latest.config.scenarios.find(item => item.name === old.name)?.enabled ?? false }));
          write.clear();
        }} />
      <div className="between">
        {scenario ? <small className="mono muted">Editing revision {revisionNumber(etag)}</small> : <Badge>Creates as inactive</Badge>}
        <div className="actions"><Link className="button secondary" to="/scenarios">Cancel</Link>
          <Button tone="primary" type="submit" disabled={write.busy || write.issue?.stale || removed || !catalog.config.services.length}>
            {write.busy ? "Saving…" : scenario ? "Save changes" : "Create scenario"}</Button>
        </div>
      </div>
      {scenario && !removed && <Card title="Scenario actions">
        <p>{scenario.enabled ? "Stop injecting faults for new requests, or delete this scenario." : "Delete this saved scenario and its rules."}</p>
        <div className="actions">
          {scenario.enabled && <Button onClick={() => setConfirmation("deactivate")} disabled={write.busy || write.issue?.stale}>Deactivate</Button>}
          <Button tone="danger" onClick={() => setConfirmation("delete")} disabled={write.busy || write.issue?.stale}>Delete scenario</Button>
        </div>
      </Card>}
    </form>
    {confirmation && <Confirm title={confirmation === "delete" ? "Delete this scenario?" : "Deactivate this scenario?"}
      note={confirmation === "delete" ? "The saved rules and activation state will be removed." : "New requests will stop using this scenario. Unsaved changes in this editor will be discarded."}
      label={confirmation === "delete" ? "Delete scenario" : "Deactivate"} close={() => setConfirmation(undefined)} apply={() => {
        setConfirmation(undefined);
        void write.run(() => confirmation === "delete" ? client.mutate(path, "DELETE", etag) :
          client.mutate(path + "/deactivate", "POST", etag), () => go("/scenarios"));
      }} />}
  </>;
}

export function ExistingServiceEditor({ id, ...control }: ControlProps & { id: string }) {
  const current = control.catalog.config.services.find(service => service.name === id);
  const [initial] = useState(current);
  return current || initial ? <ServiceEditor {...control} service={current ?? initial} /> :
    <Blank>This service is unavailable. <Link to="/services">Back to services</Link></Blank>;
}

export function ExistingScenarioEditor({ id, ...control }: ControlProps & { id: string }) {
  const current = control.catalog.config.scenarios.find(scenario => scenario.name === id);
  const [initial] = useState(current);
  return current || initial ? <ScenarioEditor {...control} scenario={current ?? initial} /> :
    <Blank>This scenario is unavailable. <Link to="/scenarios">Back to scenarios</Link></Blank>;
}
