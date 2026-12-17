import { useState } from "react";
import guidance from "../../../docs/resilience-testing.md?raw";
import example from "../../../examples/resilience/README.md?raw";
import type { Client } from "../api";
import { Blank, Button, Card, Field, go, Heading, Link, Notice } from "../ui";
import {
  download,
  isStatus,
  saveBlob,
  savedSuite,
  suiteList,
  useAction,
  useRead,
  yamlRequest,
} from "./data";
import type { SuiteRecord } from "./model";
import { caseIntents, maxDefinitionBytes, suiteAPI, suiteRoute } from "./model";
import { Problem, ReviewDialog } from "./view";

export function IntegrationExample() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button tone="text-button" onClick={() => setOpen(true)}>
        View local integration example
      </Button>
      {open && (
        <ReviewDialog
          title="Local integration example"
          close={() => setOpen(false)}
        >
          <p>
            Start the synthetic banking application with{" "}
            <code>go run ./examples/resilience</code>. Configure the application
            in the runner’s startup allowlist.
          </p>
          <p>
            Copy the incoming <code>X-Stresswire-Test-Context</code> header onto
            relevant dependency calls routed through Stresswire. Keep the header
            value out of application logs and tracing.
          </p>
          <p>
            <code>make smoke-resilience</code> verifies both the passing
            fallback-and-recovery case and the deliberately failing application
            assertion.
          </p>
          <div className="actions">
            <Button
              onClick={() =>
                saveBlob(
                  new Blob([example], { type: "text/markdown" }),
                  "stresswire-local-example.md",
                )
              }
            >
              Download example guide
            </Button>
            <Button
              onClick={() =>
                saveBlob(
                  new Blob([guidance], { type: "text/markdown" }),
                  "stresswire-resilience-testing.md",
                )
              }
            >
              Download assertion reference
            </Button>
            <Button onClick={() => setOpen(false)}>Close</Button>
          </div>
        </ReviewDialog>
      )}
    </>
  );
}

export function Transfer({ client }: { client: Client }) {
  const suites = useRead<SuiteRecord[]>(client, "/test-suites");
  const [value, setValue] = useState("");
  const [fileName, setFileName] = useState("");
  const [fileError, setFileError] = useState("");
  const [valid, setValid] = useState(false);
  const [replaceID, setReplaceID] = useState("");
  const [exportID, setExportID] = useState("");
  const [review, setReview] = useState<{ record: SuiteRecord; tag: string }>();
  const [reading, setReading] = useState(false);
  const action = useAction();
  const exporter = useAction();
  const isReplacement =
    isStatus(action.error, 409) ||
    isStatus(action.error, 412) ||
    Boolean(replaceID);
  const oversized = new TextEncoder().encode(value).length > maxDefinitionBytes;
  const exportSuite = suites.value?.data.find(
    (item) => item.suite.id === exportID,
  );
  const candidates = suites.value?.data ?? [];

  function edit(text: string) {
    setValue(text);
    setValid(false);
    setReplaceID("");
    setReview(undefined);
    action.clear();
  }

  async function choose(file?: File) {
    if (!file) return;
    if (file.size > maxDefinitionBytes) {
      setFileError("Choose a YAML file no larger than 32 KiB.");
      return;
    }
    setReading(true);
    setFileError("");
    try {
      edit(await file.text());
      setFileName(file.name);
    } catch {
      setFileError("The chosen file could not be read.");
    } finally {
      setReading(false);
    }
  }

  function validate() {
    setValid(false);
    setReview(undefined);
    void action.perform(async () => {
      const result = await client.data<{ valid: true }>(
        "/test-definitions/validate",
        yamlRequest(value),
      );
      setValid(result.data.valid === true);
    });
  }

  function commit(etag?: string) {
    setReview(undefined);
    void action.perform(
      async () => {
        const { data } = await client.data<SuiteRecord>(
          "/test-definitions/import",
          yamlRequest(value, etag),
        );
        go(suiteRoute(data.suite.id));
      },
      (error) => {
        if (isStatus(error, 409) || isStatus(error, 412)) suites.reload();
      },
    );
  }

  return (
    <>
      <Heading title="YAML transfer" note="Resilience / Suites">
        <Link className="button secondary" to={suiteList}>
          Back to suites
        </Link>
      </Heading>
      <div className="resilience-transfer">
        <Card title="Import test definition">
          <p>Upload a YAML file or paste a portable test definition.</p>
          <Field label="Choose YAML file">
            <input
              type="file"
              accept=".yaml,.yml,text/yaml,application/yaml"
              disabled={reading || action.busy}
              onChange={(event) => {
                const file = event.target.files?.[0];
                event.target.value = "";
                void choose(file);
              }}
            />
          </Field>
          {fileName && <small className="mono wrap">{fileName}</small>}
          {fileError && (
            <Notice title="File unavailable" tone="error">
              {fileError}
            </Notice>
          )}
          <Field label="Test definition YAML">
            <textarea
              className="mono code"
              rows={8}
              spellCheck={false}
              value={value}
              disabled={action.busy || reading}
              onChange={(event) => {
                setFileError("");
                setFileName("");
                edit(event.target.value);
              }}
            />
          </Field>
          {oversized && (
            <Notice title="Definition exceeds 32 KiB" tone="error">
              Reduce the YAML size before validating.
            </Notice>
          )}
          {valid && !isReplacement && (
            <Notice title="Definition is valid" tone="active">
              Import it as a new suite, or choose a saved suite to review a
              replacement.
            </Notice>
          )}
          {valid && isReplacement && (
            <Notice title="Review the saved revision before replacing">
              {isStatus(action.error, 412)
                ? "The saved revision changed during review."
                : "Replacement requires the latest reviewed revision of the suite named in the YAML."}
            </Notice>
          )}
          {Boolean(action.error) &&
            !isStatus(action.error, 409) &&
            !isStatus(action.error, 412) && (
              <Problem
                title={
                  valid
                    ? "Could not import definition"
                    : "Definition validation failed"
                }
                error={action.error}
              />
            )}
          {valid && candidates.length > 0 && (
            <Field label="Saved suite to replace">
              <select
                value={replaceID}
                disabled={action.busy}
                onChange={(event) => {
                  setReplaceID(event.target.value);
                  setReview(undefined);
                }}
              >
                <option value="">Import a new suite</option>
                {candidates.map((item) => (
                  <option key={item.suite.id} value={item.suite.id}>
                    {item.suite.id}
                  </option>
                ))}
              </select>
            </Field>
          )}
          <div className="actions">
            <Button
              disabled={!value.trim() || oversized || action.busy || reading}
              onClick={validate}
            >
              Validate YAML
            </Button>
            {isReplacement ? (
              <Button
                tone="primary"
                disabled={!valid || !replaceID || action.busy || oversized}
                onClick={() =>
                  void action.perform(async () =>
                    setReview(await savedSuite(client, replaceID)),
                  )
                }
              >
                Review replacement
              </Button>
            ) : (
              <Button
                tone="primary"
                disabled={!valid || action.busy || oversized}
                onClick={() => commit()}
              >
                Import suite
              </Button>
            )}
          </div>
        </Card>
        <Card title="Export test definition">
          {suites.loading && <Blank>Loading suites…</Blank>}
          <Problem
            title="Could not load suites"
            error={suites.error}
            retry={suites.reload}
          />
          {suites.value && !candidates.length && (
            <p>No saved suite is available to export.</p>
          )}
          {candidates.length > 0 && (
            <>
              <Field label="Saved suite">
                <select
                  value={exportID}
                  onChange={(event) => setExportID(event.target.value)}
                >
                  <option value="">Choose suite…</option>
                  {candidates.map((item) => (
                    <option key={item.suite.id} value={item.suite.id}>
                      {item.suite.id}
                    </option>
                  ))}
                </select>
              </Field>
              {exportSuite && (
                <small className="mono muted">
                  Definition revision {exportSuite.revision}
                </small>
              )}
              <Problem title="Could not export YAML" error={exporter.error} />
              <Button
                disabled={!exportSuite || exporter.busy}
                onClick={() =>
                  void exporter.perform(() =>
                    download(
                      client,
                      suiteAPI(exportID) + "/export",
                      exportID + ".yaml",
                      "yaml",
                    ),
                  )
                }
              >
                Download YAML
              </Button>
            </>
          )}
        </Card>
      </div>
      {review && (
        <ReviewDialog
          title="Replace saved definition?"
          close={() => setReview(undefined)}
        >
          <p>
            Replace <strong>{review.record.suite.id}</strong> at revision{" "}
            {review.record.revision}. This replaces the following saved cases.
          </p>
          {review.record.suite.tests.length ? (
            <ol className="resilience-order-preview">
              {review.record.suite.tests.map((test) => (
                <li key={test.id} className="mono">
                  {test.id} · {caseIntents[test.intent ?? "legacy"]}
                </li>
              ))}
            </ol>
          ) : (
            <p>The existing suite is empty.</p>
          )}
          <details>
            <summary>Review incoming YAML and case intents</summary>
            <pre className="code">{value}</pre>
          </details>
          <p>
            Omitting intent preserves legacy rules. Check any intent changes
            before replacing. Retained run reports keep their original
            definitions.
          </p>
          <div className="actions">
            <Button autoFocus onClick={() => setReview(undefined)}>
              Cancel
            </Button>
            <Button tone="primary" onClick={() => commit(review.tag)}>
              Replace suite
            </Button>
          </div>
        </ReviewDialog>
      )}
    </>
  );
}
