import type { Client, Config } from "../api";
import type { Connection } from "../state";
import { Blank, Heading, Link } from "../ui";
import { suiteList } from "./data";
import { identifiers } from "./model";
import { History, RunDetails } from "./runs";
import type { SuiteView } from "./suites";
import { Suites, SuiteWorkspace } from "./suites";
import { Transfer } from "./transfer";

export { ResilienceOverview } from "./runs";

export function Resilience({
  client,
  path,
  config,
  catalogTag,
  hint,
  connection,
  reset,
}: {
  client: Client;
  path: string;
  config?: Config;
  catalogTag?: string;
  hint: number;
  connection: Connection;
  reset: string;
}) {
  const parts = path.split("/").slice(3);
  const [section, id, third, test, action] = parts;
  let screen = (
    <>
      <Heading title="Resilience page unavailable" />
      <Blank>
        The test definition or route could not be found.{" "}
        <Link to={suiteList}>Back to suites</Link>
      </Blank>
    </>
  );
  if (!section && parts.length <= 1) screen = <Suites client={client} />;
  else if (section === "history" && parts.length === 1)
    screen = <History client={client} hint={hint} />;
  else if (section === "transfer" && parts.length === 1)
    screen = <Transfer client={client} />;
  else if (
    section === "runs" &&
    parts.length === 2 &&
    /^[1-9]\d*$/.test(id) &&
    Number.isSafeInteger(Number(id))
  ) {
    screen = (
      <RunDetails
        key={id}
        client={client}
        id={Number(id)}
        hint={hint}
        connection={connection}
        reset={reset}
      />
    );
  } else if (section === "suites" && id && identifiers.test(id)) {
    let view: SuiteView | undefined;
    if (parts.length === 2) view = "suite";
    else if (parts.length === 3 && third === "edit") view = "order";
    else if (parts.length === 3 && third === "new-test") view = "new-test";
    else if (third === "tests" && test && identifiers.test(test)) {
      if (parts.length === 4) view = "case";
      else if (parts.length === 5 && action === "edit") view = "edit-test";
    }
    if (view)
      screen = (
        <SuiteWorkspace
          key={id}
          client={client}
          id={id}
          testID={test}
          view={view}
          config={config}
          catalogTag={catalogTag}
          hint={hint}
        />
      );
  }
  return <div className="resilience-workspace">{screen}</div>;
}
