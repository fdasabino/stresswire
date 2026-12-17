import type {
  AnchorHTMLAttributes,
  ButtonHTMLAttributes,
  ReactNode,
} from "react";
import {
  cloneElement,
  isValidElement,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import type { Fault, RequestEntry } from "./api";

export const servicePath = (id: string) =>
  "/services/" + encodeURIComponent(id);
export const scenarioPath = (id: string) =>
  "/scenarios/" + encodeURIComponent(id);
export const trafficPath = (sequence: number, detail = false) =>
  "/traffic/" + sequence + (detail ? "/details" : "");

export function go(to: string) {
  if (location.pathname === "/app" + to && !location.search) return;
  history.pushState(null, "", "/app" + to);
  window.dispatchEvent(new PopStateEvent("popstate"));
}

export function Link({
  to,
  children,
  ...rest
}: AnchorHTMLAttributes<HTMLAnchorElement> & { to: string }) {
  return (
    <a
      {...rest}
      href={"/app" + to}
      onClick={(event) => {
        if (
          event.defaultPrevented ||
          event.button ||
          event.metaKey ||
          event.ctrlKey ||
          event.shiftKey ||
          event.altKey
        )
          return;
        event.preventDefault();
        go(to);
      }}
    >
      {children}
    </a>
  );
}

export function Button({
  tone = "secondary",
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { tone?: string }) {
  return <button type="button" className={"button " + tone} {...rest} />;
}

export function Heading({
  title,
  note,
  children,
}: {
  title: string;
  note?: string;
  children?: ReactNode;
}) {
  return (
    <header className="page-heading">
      <div>
        <h1>{title}</h1>
        {note && <p>{note}</p>}
      </div>
      {children && <div className="page-actions">{children}</div>}
    </header>
  );
}

export function Card({
  title,
  children,
  className = "",
}: {
  title?: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={"card " + className}>
      {title && <h2>{title}</h2>}
      {children}
    </section>
  );
}

export function Notice({
  title,
  children,
  tone = "warning",
}: {
  title: string;
  children?: ReactNode;
  tone?: string;
}) {
  return (
    <div
      className={"notice " + tone}
      role={tone === "error" ? "alert" : "status"}
    >
      <span className="dot" />
      <div>
        <strong>{title}</strong>
        {children && <div>{children}</div>}
      </div>
    </div>
  );
}

export function Badge({
  children,
  tone = "neutral",
}: {
  children: ReactNode;
  tone?: string;
}) {
  return <span className={"badge " + tone}>{children}</span>;
}

export function Table({
  label,
  headings,
  children,
  className = "",
}: {
  label: string;
  headings: string[];
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={"table-frame " + className}>
      <table role="table" aria-label={label}>
        <thead>
          <tr>
            {headings.map((heading, index) => (
              <th key={index} scope="col">
                {heading || <span className="sr-only">Actions</span>}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  );
}

export function Blank({ children }: { children: ReactNode }) {
  return (
    <div className="blank" role="status">
      {children}
    </div>
  );
}

export function Rows({ values }: { values: Array<[string, ReactNode]> }) {
  return (
    <dl className="rows">
      {values.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd className="mono">{value ?? "—"}</dd>
        </div>
      ))}
    </dl>
  );
}

export function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: ReactNode;
}) {
  const labelID = useId();
  const hintID = useId();
  if (
    !hint ||
    !isValidElement<{
      "aria-labelledby"?: string;
      "aria-describedby"?: string;
    }>(children)
  ) {
    return (
      <label className="field">
        {label}
        {children}
        {hint && <small>{hint}</small>}
      </label>
    );
  }
  return (
    <label className="field">
      <span id={labelID}>{label}</span>
      {cloneElement(children, {
        "aria-labelledby": children.props["aria-labelledby"] ?? labelID,
        "aria-describedby": [children.props["aria-describedby"], hintID]
          .filter(Boolean)
          .join(" "),
      })}
      <small id={hintID}>{hint}</small>
    </label>
  );
}

export function Confirm({
  title,
  note,
  label,
  apply,
  close,
  tone = "danger",
}: {
  title: string;
  note: string;
  label: string;
  apply: () => void;
  close: () => void;
  tone?: string;
}) {
  const box = useModal();
  const titleID = useId();
  return (
    <dialog
      ref={box}
      onCancel={(event) => {
        event.preventDefault();
        close();
      }}
      aria-labelledby={titleID}
    >
      <h2 id={titleID}>{title}</h2>
      <p>{note}</p>
      <div className="actions">
        <Button autoFocus onClick={close}>
          Cancel
        </Button>
        <Button tone={tone} onClick={apply}>
          {label}
        </Button>
      </div>
    </dialog>
  );
}

export function useModal() {
  const box = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const dialog = box.current;
    const trigger = document.activeElement;
    dialog?.showModal();
    return () => {
      dialog?.close();
      if (trigger instanceof HTMLElement && trigger.isConnected)
        trigger.focus({ preventScroll: true });
    };
  }, []);
  return box;
}

export function Pager<T>({
  items,
  render,
  label,
}: {
  items: T[];
  render: (visible: T[]) => ReactNode;
  label: string;
}) {
  const [page, setPage] = useState(0);
  const size = 25;
  const last = Math.max(0, Math.ceil(items.length / size) - 1);
  const current = Math.min(page, last);
  return (
    <>
      {render(items.slice(size * current, size * (current + 1)))}
      <div className="between table-footer">
        <span>
          {items.length} {items.length === 1 ? label.replace(/s$/, "") : label}
        </span>
        {last > 0 && (
          <div className="actions">
            <Button
              disabled={current === 0}
              onClick={() => setPage(current - 1)}
            >
              Previous
            </Button>
            <span aria-live="polite">
              Page {current + 1} of {last + 1}
            </span>
            <Button
              disabled={current === last}
              onClick={() => setPage(current + 1)}
            >
              Next
            </Button>
          </div>
        )}
      </div>
    </>
  );
}

export const faultNames: Record<Fault["type"], string> = {
  latency: "Latency",
  http_error: "HTTP error",
  rate_limit: "Rate limit",
  response_replacement: "Response replacement",
  malformed_json: "Malformed JSON",
};

export function faultSummary(fault: Fault) {
  const name = faultNames[fault.type];
  if (fault.type === "latency") return name + " · " + fault.duration;
  if (fault.type === "http_error" || fault.type === "response_replacement")
    return name + " · " + fault.status;
  return name;
}

export const outcomeNames: Record<RequestEntry["request"]["outcome"], string> =
  {
    forwarded: "Forwarded",
    injected: "Injected response",
    upstream_error: "Upstream error",
    deadline_exceeded: "Deadline exceeded",
    cancelled: "Cancelled",
    rejected: "Rejected",
    unrouted: "Unrouted",
    overloaded: "Overloaded",
    response_interrupted: "Response interrupted",
  };

export function actionName(action: string) {
  const words = action.replaceAll("_", " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

export const utcTime = (date: string) =>
  new Date(date).toISOString().slice(11, 23);
export const utcDate = (date: string) =>
  new Date(date).toISOString().slice(0, 23).replace("T", " ");
export const revisionNumber = (etag: string) => etag.slice(5, -1);

export function Outcomes({ request }: { request: RequestEntry["request"] }) {
  return (
    <div className="badges">
      {request.fault && (
        <Badge tone="fault">{faultNames[request.fault]} injected</Badge>
      )}
      {request.upstream_error && <Badge tone="error">Upstream error</Badge>}
      {request.outcome === "forwarded" ||
      request.outcome === "injected" ||
      request.outcome === "upstream_error" ? (
        !request.fault &&
        !request.upstream_error && (
          <Badge tone={request.forwarded ? "active" : "neutral"}>
            {outcomeNames[request.outcome]}
          </Badge>
        )
      ) : (
        <Badge>{outcomeNames[request.outcome]}</Badge>
      )}
    </div>
  );
}

export function CopyValue({ value, label }: { value: string; label: string }) {
  const [result, setResult] = useState("");
  const code = useRef<HTMLElement>(null);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setResult("Copied");
    } catch {
      const selection = window.getSelection();
      if (code.current && selection) selection.selectAllChildren(code.current);
      setResult("Copy manually");
    }
  }
  return (
    <div className="copy-value">
      <code className="mono wrap" ref={code}>
        {value}
      </code>
      <button
        type="button"
        onClick={() => void copy()}
        aria-label={label}
        onBlur={() => setResult("")}
      >
        <svg
          viewBox="0 0 20 20"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.5"
          aria-hidden="true"
        >
          <rect x="7" y="7" width="10" height="11" rx="2" />
          <path d="M4.5 13A2 2 0 0 1 3 11V4a2 2 0 0 1 2-2h6a2 2 0 0 1 2 2v.5" />
        </svg>
        <span role="status">{result || "Copy"}</span>
      </button>
    </div>
  );
}
