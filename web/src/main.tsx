import "@fontsource/ibm-plex-mono/latin-400.css";
import "@fontsource/ibm-plex-mono/latin-500.css";
import "@fontsource/ibm-plex-sans/latin-400.css";
import "@fontsource/ibm-plex-sans/latin-500.css";
import "@fontsource/ibm-plex-sans/latin-600.css";
import type { FormEvent } from "react";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { createRoot } from "react-dom/client";
import type { Session } from "./api";
import { APIError, Client, message } from "./api";
import { Configuration, Settings } from "./configuration";
import { Resilience, ResilienceOverview } from "./resilience";
import {
  ExistingScenarioEditor,
  ExistingServiceEditor,
  ScenarioEditor,
  Scenarios,
  ServiceDetails,
  ServiceEditor,
  Services,
} from "./resources";
import { observations } from "./serviceEvidence";
import { useOperatorData, useTraffic } from "./state";
import "./style.css";
import { Overview, Traffic } from "./traffic";
import {
  Blank,
  Button,
  CopyValue,
  Field,
  go,
  Heading,
  Link,
  Notice,
  revisionNumber,
} from "./ui";

function Connect({
  expired,
  connect,
}: {
  expired: boolean;
  connect: (session: Session) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const input = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => {
    if (error && !busy) input.current?.focus();
  }, [busy, error]);
  const cli =
    "stresswire ui --no-open --management " +
    location.host +
    " --token-file .stresswire/management.token";
  const command = [
    "printf 'Authorization: Bearer %s\\n' \\",
    '  "$(cat .stresswire/management.token)" | \\',
    "  curl -q --noproxy '*' -fsS --header @- --request POST \\",
    "  " + location.origin + "/api/v1/browser/bootstrap",
  ].join("\n");

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || !input.current) return;
    const code = input.current.value.trim();
    input.current.value = "";
    if (!code) return;
    setError("");
    setBusy(true);
    try {
      const { data } = await new Client().json<Session>(
        "/browser/session",
        "POST",
        { code },
      );
      connect(data);
    } catch (error) {
      setError(
        error instanceof APIError && error.status === 403
          ? "Open Stresswire at its exact numeric loopback management address in a browser with Fetch Metadata support."
          : message(error),
      );
      setBusy(false);
    }
  }
  return (
    <div className="connect">
      <header className="connect-header">
        <div className="brand">Stresswire</div>
        <span className="mono local-host">Management · {location.host}</span>
      </header>
      <main className="connect-layout">
        <form className="connect-form" onSubmit={submit} autoComplete="off">
          <h1>{expired ? "Session expired" : "Connect to Stresswire"}</h1>
          <p>
            {expired
              ? "Issue a fresh one-time code to reconnect."
              : "Enter the one-time code from your terminal. It expires after two minutes."}
          </p>
          <Field label="Bootstrap code">
            <input
              type="password"
              ref={input}
              required
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              maxLength={128}
              disabled={busy}
              aria-invalid={Boolean(error)}
              aria-describedby={error ? "connection-error" : undefined}
            />
          </Field>
          {error && (
            <div id="connection-error">
              <Notice title="Could not start session" tone="error">
                {error}
              </Notice>
            </div>
          )}
          <Button type="submit" tone="primary" disabled={busy}>
            {busy ? "Starting session…" : "Start session"}
          </Button>
          <p className="session-note">
            This tab stays signed in for 30 minutes. Reloading requires a new
            code. Ending the session leaves the proxy running.
          </p>
        </form>
        <aside className="connect-rail" aria-label="Terminal setup">
          <h2>Get a one-time code</h2>
          <p>
            Run <code>stresswire ui</code> using your private token file. Use
            the file beside your database or the path set at startup.
          </p>
          <CopyValue label="Copy CLI command" value={cli} />
          <details>
            <summary>Manual bootstrap with curl</summary>
            <p>
              Adjust the example file path, then use only the code from the
              response.
            </p>
            <pre className="terminal mono">{command}</pre>
          </details>
        </aside>
      </main>
    </div>
  );
}

const navigation = [
  ["Overview", "/"],
  ["Services", "/services"],
  ["Scenarios", "/scenarios"],
  ["Resilience", "/resilience"],
  ["Live traffic", "/traffic"],
  ["Configuration", "/configuration"],
  ["Settings", "/settings"],
] as const;

function App({
  session,
  cleared,
}: {
  session: Session;
  cleared: (expired: boolean) => void;
}) {
  const [pathname, setPathname] = useState(location.pathname);
  const [ending, setEnding] = useState(false);
  const [endError, setEndError] = useState("");
  const abort = useMemo(() => new AbortController(), []);
  const expire = useCallback(() => cleared(true), [cleared]);
  const client = useMemo(
    () => new Client(session.session, expire, abort.signal),
    [session.session, expire, abort],
  );
  const operator = useOperatorData(client);
  const traffic = useTraffic(client, operator.reload, operator.reset);
  const main = useRef<HTMLElement>(null);
  const previousPath = useRef(pathname);

  // Focus the committed route before the operator can focus its controls.
  useLayoutEffect(() => {
    if (previousPath.current === pathname) return;
    previousPath.current = pathname;
    main.current?.focus({ preventScroll: true });
  }, [pathname]);

  useEffect(() => {
    const changed = () => {
      setPathname(location.pathname);
      window.scrollTo(0, 0);
    };
    const close = () => {
      abort.abort();
      cleared(false);
    };
    const expiry = window.setTimeout(
      expire,
      Math.max(0, Date.parse(session.expires_at) - Date.now()),
    );
    window.addEventListener("popstate", changed);
    window.addEventListener("pagehide", close);
    return () => {
      abort.abort();
      clearTimeout(expiry);
      window.removeEventListener("popstate", changed);
      window.removeEventListener("pagehide", close);
    };
  }, [session.expires_at, expire, abort, cleared]);

  async function logout() {
    if (ending) return;
    setEnding(true);
    setEndError("");
    try {
      await client.fetch("/browser/session", {
        method: "DELETE",
        signal: AbortSignal.timeout(5000),
      });
      cleared(false);
    } catch (error) {
      if (!(error instanceof APIError && error.status === 401)) {
        setEndError(
          "Could not revoke the session. Try again or revoke browser sessions from the CLI.",
        );
      }
    } finally {
      setEnding(false);
    }
  }

  const [, view, first, second] = pathname.split("/").slice(1);
  const id = first && /^[a-z][a-z0-9_-]{0,62}$/.test(first) ? first : undefined;
  const catalog = operator.catalog;
  const evidence = useMemo(
    () =>
      observations(
        traffic.entries,
        Number(catalog && revisionNumber(catalog.etag)),
      ),
    [traffic.entries, catalog?.etag],
  );
  const viewState = {
    evidence,
    connection: traffic.connection,
    gap: Boolean(traffic.gap || traffic.retention.dropped),
  };
  const control = catalog && { client, catalog, refresh: operator.refresh };
  const lost = (
    <>
      <Heading title="Page unavailable" />
      <Blank>
        This page or resource could not be found.{" "}
        <Link to="/">Go to overview</Link>
      </Blank>
    </>
  );
  let content = lost;
  if (!view)
    content = (
      <>
        <Overview operator={operator} traffic={traffic} evidence={evidence} />
        <ResilienceOverview client={client} hint={traffic.runHint} />
      </>
    );
  else if (view === "resilience")
    content = (
      <Resilience
        client={client}
        path={pathname}
        config={catalog?.config}
        catalogTag={catalog?.etag}
        hint={traffic.runHint}
        connection={traffic.connection}
        reset={traffic.reset}
      />
    );
  else if (view === "traffic") {
    const sequence =
      first && /^[1-9][0-9]*$/.test(first) ? Number(first) : undefined;
    content = (
      <Traffic
        traffic={traffic}
        serviceIDs={
          catalog?.config.services.map((service) => service.name) ?? []
        }
        key={first === "service" ? second : "traffic"}
        initialService={first === "service" ? second : undefined}
        sequence={sequence}
        details={second === "details"}
      />
    );
  } else if (view === "settings") {
    content = (
      <Settings
        client={client}
        catalog={catalog}
        status={operator.status}
        expires={session.expires_at}
        logout={() => void logout()}
        ending={ending}
      />
    );
  } else if (!control) {
    content = (
      <Blank>
        {operator.loadError
          ? "The catalog is unavailable."
          : "Loading configuration…"}
      </Blank>
    );
  } else if (view === "services") {
    const service = control.catalog.config.services.find(
      (item) => item.name === id,
    );
    if (!first) content = <Services catalog={control.catalog} {...viewState} />;
    else if (first === "create" && second === "new")
      content = <ServiceEditor key="new-service" {...control} />;
    else if (id && second === "edit")
      content = <ExistingServiceEditor key={id} id={id} {...control} />;
    else if (service && !second)
      content = (
        <ServiceDetails
          {...viewState}
          key={service.name}
          service={service}
          {...control}
        />
      );
  } else if (view === "scenarios") {
    const scenario = control.catalog.config.scenarios.find(
      (item) => item.name === id,
    );
    if (!first) content = <Scenarios {...control} />;
    else if (first === "create" && second === "new")
      content = <ScenarioEditor key="new-scenario" {...control} />;
    else if (scenario && second === "activate")
      content = (
        <Scenarios key={scenario.name} chosen={scenario.name} {...control} />
      );
    else if (id && !second)
      content = <ExistingScenarioEditor key={id} id={id} {...control} />;
  } else if (view === "configuration" && (!first || first === "yaml")) {
    content = <Configuration {...control} yaml={first === "yaml"} />;
  }

  const connection = {
    connecting: "Connecting",
    live: "Connected",
    disconnected: "Reconnecting",
    capacity: "Stream at capacity",
  };
  return (
    <div className="shell">
      <a className="skip" href="#content">
        Skip to content
      </a>
      <aside className="sidebar">
        <div>
          <Link className="brand" to="/">
            Stresswire
          </Link>
          <nav aria-label="Main navigation">
            {navigation.map(([title, to]) => (
              <Link
                key={to}
                to={to}
                aria-current={to === "/" + (view || "") ? "page" : undefined}
              >
                {title}
              </Link>
            ))}
          </nav>
        </div>
        <div className="sidebar-foot">
          <div>Management listener</div>
          <span className="mono local-host">{location.host}</span>
        </div>
      </aside>
      <div className="workspace">
        <header className="topbar">
          <div className="process-meta">
            <span className="mode-label">Managed mode</span>
            <span className="mono">
              Revision{" "}
              {catalog
                ? revisionNumber(catalog.etag)
                : (operator.status?.revision ?? "—")}
            </span>
          </div>
          <div className="session-tools">
            <div
              className={
                traffic.connection === "live" ? "connected" : "waiting"
              }
              role="status"
            >
              <span className="dot" aria-hidden="true" />
              {connection[traffic.connection]}
              <span className="sr-only"> event stream</span>
            </div>
            <Button
              tone="text-button"
              onClick={() => void logout()}
              disabled={ending}
            >
              {ending ? "Ending session…" : "End session"}
            </Button>
          </div>
        </header>
        <main className="content" id="content" ref={main} tabIndex={-1}>
          {operator.loadError && (
            <Notice title="Could not refresh the process" tone="error">
              {operator.loadError}{" "}
              <Button onClick={() => void operator.reload()}>Retry</Button>
            </Notice>
          )}
          {endError && (
            <Notice title="Session is still open" tone="error">
              {endError}{" "}
              <Button onClick={() => cleared(false)}>
                Disconnect this tab
              </Button>
            </Notice>
          )}
          {content}
        </main>
      </div>
    </div>
  );
}

function Root() {
  const [session, setSession] = useState<Session>();
  const [expired, setExpired] = useState(false);
  const clear = useCallback((wasExpired: boolean) => {
    setSession(undefined);
    setExpired(wasExpired);
  }, []);
  return session ? (
    <App session={session} cleared={clear} />
  ) : (
    <Connect
      expired={expired}
      connect={(data) => {
        if (expired && location.pathname.startsWith("/app/traffic/"))
          go("/traffic");
        setSession(data);
        setExpired(false);
      }}
    />
  );
}

const node = document.getElementById("root");
if (!node) throw new Error("Missing Stresswire application root");
createRoot(node).render(<Root />);
