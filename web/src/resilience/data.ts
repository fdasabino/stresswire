import { useEffect, useRef, useState } from "react";
import type { Client } from "../api";
import { APIError } from "../api";
import type { RunPage, SuiteRecord } from "./model";
import { active, downloadReady, root, runHistoryAPI, suiteAPI } from "./model";

type Payload<T> = { data: T; etag: string | null };
type ReadState<T> = { path: string; value?: Payload<T>; error?: unknown };

export function useRead<T>(
  client: Client,
  path: string,
  hint = 0,
  interval = 0,
  keepPolling?: (value: T) => boolean,
) {
  const [stored, setStored] = useState<ReadState<T>>();
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    let timer: number | undefined;
    async function read() {
      let again = interval > 0;
      try {
        const value = await client.data<T>(path, { signal });
        if (signal.aborted) return;
        setStored({ path, value });
        if (keepPolling) again &&= keepPolling(value.data);
      } catch (error) {
        if (signal.aborted) return;
        setStored((previous) => ({
          path,
          value: previous?.path === path ? previous.value : undefined,
          error,
        }));
      }
      if (!signal.aborted && again) timer = window.setTimeout(read, interval);
    }
    void read();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [client, path, hint, interval, retry, keepPolling]);
  const current = stored?.path === path ? stored : undefined;
  return {
    ...current,
    loading: current === undefined,
    reload: () => setRetry((n) => n + 1),
  };
}

export function useLatestRun(client: Client, hint: number, summary = false) {
  const result = useRead<RunPage>(
    client,
    summary ? runHistoryAPI(1) : "/test-runs?limit=1",
    hint,
    3000,
  );
  const latest = result.value?.data.items[0];
  return {
    ...result,
    latest,
    occupied: latest && active(latest.state) ? latest : undefined,
  };
}

export function useAction() {
  const pending = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  async function perform(
    action: () => Promise<void>,
    onError?: (error: unknown) => void,
  ) {
    if (pending.current) return;
    pending.current = true;
    setBusy(true);
    setError(undefined);
    try {
      await action();
    } catch (problem) {
      setError(problem);
      onError?.(problem);
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }
  return { busy, error, perform, clear: () => setError(undefined) };
}

export function isStatus(problem: unknown, status: number) {
  return problem instanceof APIError && problem.status === status;
}

export function suiteETag(etag: string | null) {
  if (!etag || !/^"suite-[1-9][0-9]*"$/.test(etag))
    throw new Error("Missing suite revision");
  return etag;
}

export async function savedSuite(client: Client, id: string) {
  const { data, etag } = await client.data<SuiteRecord>(suiteAPI(id));
  return { record: data, tag: suiteETag(etag) };
}

export function yamlRequest(yaml: string, etag?: string): RequestInit {
  const headers = new Headers({ "Content-Type": "application/yaml" });
  if (etag) headers.set("If-Match", etag);
  return { method: "POST", headers, body: yaml };
}

export async function download(
  client: Client,
  path: string,
  name: string,
  kind: "json" | "yaml" | "xml",
) {
  const response = await client.fetch(path);
  if (!downloadReady(response.headers.get("Content-Type"), kind)) {
    throw new APIError(
      502,
      "report_type",
      "Stresswire returned an unexpected download format.",
    );
  }
  saveBlob(await response.blob(), name);
}

export function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  try {
    link.href = url;
    link.download = name;
    document.body.append(link);
    link.click();
  } finally {
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
}

export const suiteList = root;
export const historyRoute = root + "/history";
