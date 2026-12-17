import type { ReactNode } from "react";
import { useId, useLayoutEffect, useState } from "react";
import type { Client } from "../api";
import { APIError, message } from "../api";
import { Badge, Button, Card, Link, Notice, Table, useModal } from "../ui";
import {
  historyRoute,
  isStatus,
  savedSuite,
  suiteList,
  useAction,
} from "./data";
import type { State, SuiteRecord } from "./model";
import { states } from "./model";

export function RunStatus({ state }: { state: State }) {
  const { label, tone } = states[state];
  return <Badge tone={tone}>{label}</Badge>;
}

export function TestIntent({ children }: { children: ReactNode }) {
  return (
    <span className="test-intent">
      <span className="muted small">Test intent</span> {children}
    </span>
  );
}

export function Sections({ current }: { current: "suites" | "history" }) {
  return (
    <nav className="section-nav" aria-label="Resilience sections">
      <Link
        to={suiteList}
        aria-current={current === "suites" ? "page" : undefined}
      >
        Suites
      </Link>
      <Link
        to={historyRoute}
        aria-current={current === "history" ? "page" : undefined}
      >
        Run history
      </Link>
    </nav>
  );
}

export function Problem({
  title,
  error,
  retry,
}: {
  title: string;
  error: unknown;
  retry?: () => void;
}) {
  if (!error) return null;
  // Transport and parser exceptions can include input or implementation details.
  return (
    <Notice title={title} tone="error">
      {error instanceof APIError
        ? message(error)
        : "The operation could not be completed. Check the local process."}
      {retry && (
        <div className="resilience-retry">
          <Button onClick={retry}>Retry</Button>
        </div>
      )}
    </Notice>
  );
}

export function AdaptiveTable({
  label,
  headings,
  rows,
}: {
  label: string;
  headings: string[];
  rows: { key: string | number; cells: ReactNode[] }[];
}) {
  return (
    <>
      <Table label={label} headings={headings} className="resilience-table">
        {rows.map((row) => (
          <tr key={row.key}>
            {row.cells.map((cell, index) => (
              <td key={index}>{cell}</td>
            ))}
          </tr>
        ))}
      </Table>
      <ul className="resilience-records" aria-label={label}>
        {rows.map((row) => (
          <li key={row.key}>
            <div className="strong">{row.cells[0]}</div>
            <dl className="resilience-record-fields">
              {row.cells.slice(1).map((cell, index) =>
                headings[index + 1] ? (
                  <div key={index}>
                    <dt>{headings[index + 1]}</dt>
                    <dd>{cell}</dd>
                  </div>
                ) : null,
              )}
            </dl>
            {row.cells
              .slice(1)
              .map(
                (cell, index) =>
                  !headings[index + 1] && <div key={index}>{cell}</div>,
              )}
          </li>
        ))}
      </ul>
    </>
  );
}

export function ReviewDialog({
  title,
  children,
  close,
  focusTitle = false,
}: {
  title: string;
  children: ReactNode;
  close: () => void;
  focusTitle?: boolean;
}) {
  const box = useModal();
  const titleID = useId();
  useLayoutEffect(() => {
    if (!focusTitle || !box.current) return;
    box.current.querySelector("h2")?.focus({ preventScroll: true });
    box.current.scrollTop = 0;
  }, [box, focusTitle]);
  return (
    <dialog
      ref={box}
      aria-labelledby={titleID}
      className="resilience-dialog"
      onCancel={(event) => {
        event.preventDefault();
        close();
      }}
    >
      <h2 id={titleID} tabIndex={focusTitle ? -1 : undefined}>
        {title}
      </h2>
      <div className="stack-sm">{children}</div>
    </dialog>
  );
}

export function StaleReview({
  client,
  id,
  error,
  accept,
  render,
}: {
  client: Client;
  id: string;
  error: unknown;
  accept: (latest: SuiteRecord, tag: string) => boolean;
  render?: (latest: SuiteRecord) => ReactNode;
}) {
  const action = useAction();
  const [latest, setLatest] = useState<{ record: SuiteRecord; tag: string }>();
  const [cannotReapply, setCannotReapply] = useState(false);
  if (!isStatus(error, 412)) return null;
  return (
    <section className="stack-sm">
      <Notice title="The suite revision changed">
        Your draft is still here. Review the saved definition before reapplying
        your edits.
      </Notice>
      <div>
        <Button
          disabled={action.busy}
          onClick={() =>
            void action.perform(async () => {
              setLatest(await savedSuite(client, id));
              setCannotReapply(false);
            })
          }
        >
          {action.busy ? "Loading latest revision…" : "Review latest revision"}
        </Button>
      </div>
      <Problem title="Could not load the saved revision" error={action.error} />
      {latest && (
        <Card title={"Saved revision " + latest.record.revision}>
          {render ? (
            render(latest.record)
          ) : (
            <ol className="resilience-order-preview">
              {latest.record.suite.tests.map((test) => (
                <li key={test.id} className="mono">
                  {test.id}
                </li>
              ))}
            </ol>
          )}
          {cannotReapply && (
            <Notice title="This case was removed">
              Keep a copy of your draft if you want to create it as a new case.
            </Notice>
          )}
          <Button
            onClick={() => {
              if (accept(latest.record, latest.tag)) setLatest(undefined);
              else setCannotReapply(true);
            }}
          >
            Reapply draft to revised suite
          </Button>
        </Card>
      )}
    </section>
  );
}
