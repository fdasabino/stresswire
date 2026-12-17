import { useState } from "react";
import type { Service } from "./api";
import { summaryDuration } from "./duration";
import type { Observation } from "./serviceEvidence";
import { proxyBase, proxyURL, sampleCommand } from "./serviceEvidence";
import type { Connection } from "./state";
import {
  Badge,
  Button,
  CopyValue,
  Link,
  Outcomes,
  servicePath,
  trafficPath,
  useModal,
  utcDate,
} from "./ui";

export type ServiceView = {
  evidence: Map<string, Observation>;
  connection: Connection;
  gap: boolean;
};

export function ObservationNote({
  connection,
  gap,
}: Pick<ServiceView, "connection" | "gap">) {
  return (
    <p
      className={"observation-note" + (connection === "live" ? "" : " waiting")}
      role="status"
    >
      {connection === "connecting"
        ? "Loading retained traffic…"
        : connection !== "live"
          ? "Live updates paused. Last known observations may be stale."
          : gap
            ? "Some events are missing or overwritten. Only loaded requests are shown."
            : "Only retained traffic is shown. Past responses don’t indicate current health."}
    </p>
  );
}

export function LastRequest({
  observation,
  detail = false,
  loading,
}: {
  observation?: Observation;
  detail?: boolean;
  loading: boolean;
}) {
  const request = observation?.latest ?? observation?.previous;
  if (!request)
    return (
      <div className="stack-sm">
        <strong>
          {loading
            ? "Loading observations…"
            : "No request in the loaded window"}
        </strong>
        {detail && !loading && (
          <p>
            Send a request through the proxy to see the outcome here. Older
            requests may have rolled out of the window.
          </p>
        )}
      </div>
    );
  const r = request.request;
  return (
    <div className="observation">
      {!observation?.latest && (
        <Badge tone="warning">Different revision · historical only</Badge>
      )}
      <div className="actions">
        {r.status > 0 && <strong className="mono">HTTP {r.status}</strong>}
        <Outcomes request={r} />
      </div>
      <time className="mono" dateTime={request.at}>
        {utcDate(request.at)} UTC
      </time>
      {detail && (
        <>
          <p>
            {r.method} ·{" "}
            {r.forwarded ? "Upstream dispatched" : "No upstream dispatch"} ·{" "}
            {summaryDuration(r.duration)}
          </p>
          <small className="muted">
            Revision {r.revision}
            {r.scenario && " · " + r.scenario}
          </small>
          <Link to={trafficPath(request.sequence, true)}>
            Inspect request #{r.request_id}
          </Link>
        </>
      )}
    </div>
  );
}

export function Routing({
  listen,
  service,
}: {
  listen: string;
  service: Service;
}) {
  const url = proxyURL(listen, service.route)!;
  const command = sampleCommand(url, service.upstream);
  return (
    <div className="routing">
      <h2>Route your application</h2>
      <p>
        Replace the upstream base URL in your app with this URL. Keep the
        remaining path.
      </p>
      <CopyValue key={url} label="Copy proxy URL" value={url} />
      <div className="route-target">
        <span className="muted">Forwards to</span>
        <code className="mono wrap">{service.upstream}</code>
      </div>
      {command && (
        <details>
          <summary>Try a local GET with curl</summary>
          <p>
            Run only against a synthetic service where GET on the base path is
            safe. This sends a real request and prints just the status.
          </p>
          <CopyValue key={command} label="Copy test command" value={command} />
        </details>
      )}
    </div>
  );
}

function BankExample({ close }: { close: () => void }) {
  const box = useModal();
  return (
    <dialog ref={box} aria-labelledby="bank-title" onCancel={close}>
      <h2 id="bank-title">Try a local bank</h2>
      <p>
        For a disposable fixture, run this in a separate POSIX terminal with
        Node.js. Leave it running until you finish.
      </p>
      <CopyValue
        label="Copy bank example"
        value={
          'node -e \'require("node:http").createServer((req,res)=>res.end("ok")).listen(8092,"127.0.0.1")\''
        }
      />
      <p>
        Add service <code>bank</code> with route <code>/bank</code> and upstream{" "}
        <code>http://127.0.0.1:8092</code>. On its details page, use the curl
        example to send a GET. Expect a forwarded HTTP 200.
      </p>
      <div className="between">
        <a
          href="https://github.com/fdasabino/stresswire/blob/main/docs/first-resilience-test.md"
          target="_blank"
          rel="noreferrer"
        >
          Full banking tutorial ↗
        </a>
        <Button autoFocus onClick={close}>
          Close
        </Button>
      </div>
    </dialog>
  );
}

export function Setup({
  service,
  listen,
}: {
  service?: Service;
  listen: string;
}) {
  const [example, setExample] = useState(false);
  return (
    <section className="setup">
      <ol aria-label="Getting started">
        <li className="done">
          <span>✓</span>Management connected
        </li>
        <li
          className={service ? "done" : ""}
          aria-current={service ? undefined : "step"}
        >
          <span>{service ? "✓" : "2"}</span>Configure a service
        </li>
        <li aria-current={service ? "step" : undefined}>
          <span>3</span>See a forwarded request
        </li>
        <li>
          <span>4</span>Try a fault
        </li>
      </ol>
      <div className="setup-body">
        <span className="eyebrow">
          {service ? "Step 3 of 4" : "Step 2 of 4"}
        </span>
        <h2>
          {service
            ? "Send a request through " + service.name
            : "Connect your first dependency"}
        </h2>
        {service ? (
          <>
            <p>
              Point your app at this URL and request a known working endpoint.
              Look for an HTTP 2xx response forwarded without a fault.
            </p>
            <CopyValue
              label="Copy proxy URL"
              value={proxyURL(listen, service.route)!}
            />
            <div className="actions">
              <Link className="button primary" to={servicePath(service.name)}>
                View routing instructions
              </Link>
              <Link className="button secondary" to="/traffic">
                Open live traffic
              </Link>
            </div>
          </>
        ) : (
          <>
            <p>
              Add the upstream your application calls and give it a route.
              Stresswire will forward requests that you send to the proxy.
            </p>
            <div className="route-diagram" aria-label="Request path">
              <div>
                <strong>Your app</strong>
                <small>HTTP client</small>
              </div>
              <div>
                <strong>Stresswire proxy</strong>
                <small className="mono">{proxyBase(listen)}</small>
              </div>
              <div>
                <strong>Dependency</strong>
                <small>Upstream URL</small>
              </div>
            </div>
            <div className="actions">
              <Link className="button primary" to="/services/create/new">
                Add first service
              </Link>
              <Button onClick={() => setExample(true)}>Bank example</Button>
              {example && <BankExample close={() => setExample(false)} />}
            </div>
          </>
        )}
      </div>
    </section>
  );
}
