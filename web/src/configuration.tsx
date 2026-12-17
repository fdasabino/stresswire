import { useEffect, useRef, useState } from "react";
import type { Client, Revision, RevisionPage, Status, Version } from "./api";
import { APIError, message } from "./api";
import type { ControlProps } from "./resources";
import type { Catalog } from "./state";
import {
  actionName,
  Badge,
  Blank,
  Button,
  Card,
  Confirm,
  Field,
  Heading,
  Link,
  Notice,
  revisionNumber,
  Rows,
  Table,
  utcDate,
} from "./ui";

function Revisions({ client, catalog }: ControlProps) {
  const [items, setItems] = useState<Revision[]>([]);
  const [next, setNext] = useState<number>();
  const [loading, setLoading] = useState(true);
  const [failed, setFailed] = useState("");
  const live = useRef<AbortController | null>(null);
  const current = revisionNumber(catalog.etag);
  function load(before?: number) {
    live.current?.abort();
    const active = new AbortController();
    live.current = active;
    const signal = active.signal;
    setLoading(true);
    setFailed("");
    const page =
      "/config/revisions?limit=25" + (before ? "&before=" + before : "");
    void client
      .data<RevisionPage>(page, { signal })
      .then(
        ({ data }) => {
          if (signal.aborted) return;
          setItems((previous) =>
            before ? [...previous, ...data.items] : data.items,
          );
          setNext(data.next_before);
        },
        (error) => {
          if (!signal.aborted) setFailed(message(error));
        },
      )
      .finally(() => {
        if (!signal.aborted) setLoading(false);
      });
  }

  useEffect(() => {
    load();
    return () => live.current?.abort();
    // This view is keyed on the catalog revision by Configuration.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [client]);

  return (
    <>
      <div className="between">
        <h2>Revision history</h2>
        <Badge tone="active">Current revision {current}</Badge>
      </div>
      {failed && (
        <Notice title="Could not load revisions" tone="error">
          {failed} <Button onClick={() => load()}>Retry</Button>
        </Notice>
      )}
      {items.length > 0 ? (
        <Table
          label="Revision history"
          className="revision-table"
          headings={["Revision", "Changed at (UTC)", "Action", "Resource"]}
        >
          {items.map((item) => (
            <tr
              key={item.revision}
              className={
                String(item.revision) === current ? "selected" : undefined
              }
            >
              <td className="mono">
                <span className="compact-label">Revision </span>
                {item.revision}
              </td>
              <td className="mono">
                {utcDate(item.changed_at)}
                <span className="compact-label"> UTC</span>
              </td>
              <td>{actionName(item.action)}</td>
              <td className="mono">{item.resource ?? "—"}</td>
            </tr>
          ))}
        </Table>
      ) : (
        !failed && (
          <Blank>
            {loading
              ? "Loading revisions…"
              : "There are no revision summaries."}
          </Blank>
        )
      )}
      <div className="between table-footer">
        <span>The latest 256 revision summaries are retained.</span>
        {next && (
          <Button disabled={loading} onClick={() => load(next)}>
            {loading ? "Loading…" : "Load older revisions"}
          </Button>
        )}
      </div>
    </>
  );
}

const maxImport = 1024 * 1024;

function Transfer({ client, catalog, refresh }: ControlProps) {
  const [yaml, setYaml] = useState("");
  const [validated, setValidated] = useState<string>();
  const [importing, setImporting] = useState(false);
  const [notice, setNotice] = useState<{
    title: string;
    text: string;
    tone: string;
  }>();
  const [busy, setBusy] = useState("");
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState("");
  const allowed =
    yaml.trim() !== "" && new TextEncoder().encode(yaml).length <= maxImport;
  const stale = validated && catalog.etag !== validated;
  const revision = revisionNumber(catalog.etag);

  function change(text: string) {
    setYaml(text);
    setValidated(undefined);
    setNotice(undefined);
  }
  async function fileRead(file: File) {
    setBusy("Reading…");
    setValidated(undefined);
    try {
      if (file.size > maxImport) throw new RangeError();
      change(await file.text());
    } catch (error) {
      setNotice({
        title: "Could not read the file",
        text:
          error instanceof RangeError
            ? "Choose a YAML file no larger than 1 MiB."
            : "Choose the file again.",
        tone: "error",
      });
    } finally {
      setBusy("");
    }
  }
  async function validate() {
    setBusy("Validating…");
    setNotice(undefined);
    setValidated(undefined);
    try {
      const current = await refresh();
      await client.data<{ valid: true }>("/config/validate", {
        method: "POST",
        headers: { "Content-Type": "application/yaml" },
        body: yaml,
      });
      setValidated(current.etag);
      setNotice({
        title: "Configuration is valid",
        text:
          "Validated against revision " + revisionNumber(current.etag) + ".",
        tone: "active",
      });
    } catch (error) {
      setNotice({
        title: "Validation failed",
        text: message(error),
        tone: "error",
      });
    } finally {
      setBusy("");
    }
  }
  async function apply() {
    if (!validated || stale || !allowed) return;
    setImporting(false);
    setBusy("Importing…");
    let committed = false;
    try {
      const { data } = await client.data<{ revision: number }>(
        "/config/import",
        {
          method: "POST",
          headers: {
            "Content-Type": "application/yaml",
            "If-Match": validated,
          },
          body: yaml,
        },
      );
      committed = true;
      change("");
      setNotice({
        title: "Catalog imported",
        text: "Revision " + data.revision + " is committed.",
        tone: "active",
      });
      await refresh();
    } catch (error) {
      const conflict = error instanceof APIError && error.status === 412;
      if (conflict) setValidated(undefined);
      setNotice(
        committed
          ? {
              title: "Catalog imported",
              text: "The change was committed. Reload to see the current catalog.",
              tone: "active",
            }
          : {
              title: conflict
                ? "Configuration revision changed"
                : "Import failed",
              text: message(error),
              tone: conflict ? "warning" : "error",
            },
      );
    } finally {
      setBusy("");
    }
  }
  async function download() {
    setExporting(true);
    setExportError("");
    try {
      const response = await client.fetch("/config/export");
      const data = await response.blob();
      const url = URL.createObjectURL(data);
      try {
        const link = document.createElement("a");
        link.href = url;
        link.download = "stresswire.yaml";
        document.body.append(link);
        link.click();
        link.remove();
      } finally {
        window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      }
    } catch (error) {
      setExportError(message(error));
    } finally {
      setExporting(false);
    }
  }
  return (
    <div className="split-wide">
      <Card title="Import YAML">
        <p>
          Import replaces the service and scenario catalog. Validate the file
          before applying it.
        </p>
        <Field
          label="Choose YAML file"
          hint="Up to 1 MiB. You can also paste YAML directly."
        >
          <input
            type="file"
            accept=".yaml,.yml,application/yaml"
            disabled={Boolean(busy)}
            onChange={(event) => {
              const file = event.target.files?.[0];
              event.target.value = "";
              if (file) void fileRead(file);
            }}
          />
        </Field>
        <Field label="YAML preview">
          <textarea
            className="mono code yaml"
            rows={10}
            value={yaml}
            disabled={Boolean(busy)}
            spellCheck={false}
            onChange={(event) => change(event.target.value)}
            placeholder="services:"
          />
        </Field>
        {notice && !stale && (
          <Notice title={notice.title} tone={notice.tone}>
            {notice.text}
          </Notice>
        )}
        {stale && (
          <Notice title="Configuration revision changed">
            Validate again before replacing the catalog.
          </Notice>
        )}
        {!allowed && yaml.trim() && (
          <Notice title="YAML exceeds 1 MiB" tone="error">
            Reduce the document size to continue.
          </Notice>
        )}
        <div className="actions">
          <Button
            onClick={() => void validate()}
            disabled={Boolean(busy) || !allowed}
          >
            {busy || "Validate YAML"}
          </Button>
          <Button
            tone="primary"
            disabled={Boolean(busy) || !validated || Boolean(stale) || !allowed}
            onClick={() => setImporting(true)}
          >
            Import and replace catalog
          </Button>
        </div>
      </Card>
      <Card title="Export YAML">
        <p>Download the current catalog and effective startup configuration.</p>
        <Rows
          values={[
            ["Revision", revision],
            ["File", "stresswire.yaml"],
          ]}
        />
        {exportError && (
          <Notice title="Export failed" tone="error">
            {exportError}
          </Notice>
        )}
        <Button onClick={() => void download()} disabled={exporting}>
          {exporting ? "Downloading…" : "Download YAML"}
        </Button>
      </Card>
      {importing && (
        <Confirm
          title="Replace the service and scenario catalog?"
          note={
            "Apply the validated YAML to revision " +
            revisionNumber(validated ?? "") +
            "."
          }
          label="Import and replace catalog"
          tone="primary"
          close={() => setImporting(false)}
          apply={() => {
            setImporting(false);
            void apply();
          }}
        />
      )}
    </div>
  );
}

export function Configuration({
  yaml,
  ...control
}: ControlProps & { yaml: boolean }) {
  return (
    <>
      <Heading title="Configuration" />
      <nav aria-label="Configuration sections" className="section-nav">
        <Link to="/configuration" aria-current={!yaml ? "page" : undefined}>
          Revisions
        </Link>
        <Link to="/configuration/yaml" aria-current={yaml ? "page" : undefined}>
          YAML import and export
        </Link>
      </nav>
      {yaml ? (
        <Transfer {...control} />
      ) : (
        <Revisions key={control.catalog.etag} {...control} />
      )}
    </>
  );
}

function uptime(seconds?: number) {
  if (seconds === undefined) return "—";
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor(seconds / 60) % 60;
  return (
    (hours ? hours + " h " : "") +
    (minutes ? minutes + " min " : "") +
    (seconds % 60) +
    " s"
  );
}

export function Settings({
  client,
  catalog,
  status,
  expires,
  logout,
  ending,
}: {
  client: Client;
  catalog?: Catalog;
  status?: Status;
  expires: string;
  logout: () => void;
  ending: boolean;
}) {
  const [version, setVersion] = useState<Version>();
  const [versionError, setVersionError] = useState("");
  useEffect(() => {
    const abort = new AbortController();
    void client.data<Version>("/version", { signal: abort.signal }).then(
      ({ data }) => {
        if (!abort.signal.aborted) setVersion(data);
      },
      (error) => {
        if (!abort.signal.aborted) setVersionError(message(error));
      },
    );
    return () => abort.abort();
  }, [client]);
  const server = catalog?.config.server;
  return (
    <>
      <Heading title="Settings" />
      <div className="split">
        <Card title="Proxy settings">
          <p>Change these settings at launch and restart the process.</p>
          <Rows
            values={[
              ["Proxy listener", server?.listen],
              ["Read header timeout", server?.read_header_timeout],
              ["Read timeout", server?.read_timeout],
              ["Write timeout", server?.write_timeout],
              ["Idle timeout", server?.idle_timeout],
              ["Shutdown timeout", server?.shutdown_timeout],
              ["Concurrent request limit", server?.max_concurrent_requests],
              ["Log level", catalog?.config.logging.level],
            ]}
          />
        </Card>
        <Card title="Connection and session">
          {versionError && (
            <Notice title="Version unavailable" tone="error">
              {versionError}
            </Notice>
          )}
          <Rows
            values={[
              ["Management listener", location.host],
              ["Version", version?.version],
              ["API version", version?.api_version],
              ["Mode", status?.mode],
              ["Uptime", uptime(status?.uptime_seconds)],
              [
                "Configuration revision",
                catalog ? revisionNumber(catalog.etag) : undefined,
              ],
              ["Session expires (UTC)", utcDate(expires)],
            ]}
          />
          <Button onClick={logout} disabled={ending}>
            {ending ? "Ending session…" : "End session"}
          </Button>
        </Card>
      </div>
    </>
  );
}
