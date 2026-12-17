import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type {
  Client,
  Config,
  Entry,
  EventPage,
  Gap,
  Metrics,
  Status,
} from "./api";
import { APIError, message } from "./api";
import {
  advanceWindow,
  readStream,
  retainedEntries,
  retentionCursor,
} from "./stream";

export type Catalog = { config: Config; etag: string };
export type Connection = "connecting" | "live" | "disconnected" | "capacity";

const capacity = 1024;

export function useOperatorData(client: Client) {
  const [catalog, setCatalog] = useState<Catalog>();
  const [status, setStatus] = useState<Status>();
  const [metrics, setMetrics] = useState<Metrics>();
  const [metricsAt, setMetricsAt] = useState<Date>();
  const [loadError, setLoadError] = useState("");
  const applied = useRef(0);

  const refresh = useCallback(
    async (signal?: AbortSignal) => {
      const { data: config, etag } = await client.data<Config>("/config", {
        signal,
      });
      if (!etag) throw new Error("Missing configuration revision");
      const revision = Number(etag.slice(5, -1));
      if (!signal?.aborted && revision >= applied.current) {
        applied.current = revision;
        setCatalog({ config, etag });
      }
      return { config, etag };
    },
    [client],
  );

  const reload = useCallback(
    async (signal?: AbortSignal) => {
      try {
        await Promise.all([
          refresh(signal),
          client.data<Status>("/status", { signal }).then(({ data }) => {
            if (!signal?.aborted) setStatus(data);
          }),
          client.data<Metrics>("/metrics", { signal }).then(({ data }) => {
            if (!signal?.aborted) {
              setMetrics(data);
              setMetricsAt(new Date());
            }
          }),
        ]);
        if (!signal?.aborted) setLoadError("");
      } catch (error) {
        if (!signal?.aborted) setLoadError(message(error));
      }
    },
    [client, refresh],
  );

  const reset = useCallback(() => {
    applied.current = 0;
    setCatalog(undefined);
    setMetrics(undefined);
    setMetricsAt(undefined);
    setStatus(undefined);
  }, []);

  useEffect(() => {
    const abort = new AbortController();
    let pending = false;
    async function poll() {
      if (pending) return;
      pending = true;
      await reload(abort.signal);
      pending = false;
    }
    void poll();
    const interval = window.setInterval(poll, 5000);
    return () => {
      abort.abort();
      clearInterval(interval);
    };
  }, [reload]);
  return {
    catalog,
    status,
    metrics,
    metricsAt,
    loadError,
    refresh,
    reload,
    reset,
  };
}

export function useTraffic(
  client: Client,
  reload: (signal?: AbortSignal) => Promise<void>,
  resetData: () => void,
) {
  const [connection, setConnection] = useState<Connection>("connecting");
  const [entries, setEntries] = useState<Entry[]>([]);
  const [retention, setRetention] = useState({
    earliest: 0,
    latest: 0,
    dropped: 0,
    capacity,
  });
  const [gap, setGap] = useState<Gap>();
  const [reset, setReset] = useState("");
  const [runHint, setRunHint] = useState(0);
  useEffect(() => {
    const abort = new AbortController();
    const signal = abort.signal;
    let id: string | undefined;
    let seen = 0;
    let pending: Entry[] = [];
    let changed = false;
    let refreshPending = false;
    let delay = 250;
    function flush() {
      if (pending.length) {
        const batch = pending;
        pending = [];
        setEntries((previous) =>
          [
            ...previous,
            ...batch.filter((entry) => entry.kind !== "test_run_changed"),
          ].slice(-capacity),
        );
        const latest = batch[batch.length - 1].sequence;
        setRetention((previous) => advanceWindow(previous, latest));
        if (batch.some((entry) => entry.kind === "test_run_changed"))
          setRunHint((n) => n + 1);
      }
      if (changed && !refreshPending) {
        changed = false;
        refreshPending = true;
        void reload(signal).finally(() => {
          refreshPending = false;
        });
      }
    }
    const timer = window.setInterval(flush, 150);

    async function seed() {
      const { data: status } = await client.data<Status>("/status", { signal });
      const { data: bounds } = await client.data<EventPage>("/events?limit=1", {
        signal,
      });
      const start = Math.max(0, bounds.latest - bounds.capacity);
      let after = start;
      let buffered: Entry[] = [];
      let page = bounds;
      while (!signal.aborted && after < bounds.latest) {
        ({ data: page } = await client.data<EventPage>(
          "/events?limit=100&after=" + after,
          { signal },
        ));
        buffered = buffered.concat(page.items).slice(-capacity);
        if (page.next <= after || !page.items.length) break;
        after = page.next;
      }
      if (signal.aborted) return;
      setRetention({
        earliest: page.earliest,
        latest: page.latest,
        dropped: page.dropped,
        capacity: page.capacity,
      });
      setEntries(buffered.filter((entry) => entry.kind !== "test_run_changed"));
      const first = buffered[0]?.sequence;
      if (first && first > start + 1)
        setGap({
          earliest: first,
          first_missing: start + 1,
          last_missing: first - 1,
        });
      seen = after;
      id = retentionCursor(status.process_id, after);
    }

    async function connect() {
      while (!signal.aborted) {
        try {
          if (!id) await seed();
          if (signal.aborted) return;
          const response = await client.fetch("/events/stream", {
            signal,
            headers: id ? { "Last-Event-ID": id } : undefined,
          });
          await readStream(response, (frame) => {
            if (signal.aborted) return;
            id = frame.id;
            switch (frame.kind) {
              case "ready":
                delay = 250;
                setConnection("live");
                setRetention(frame.data);
                setRunHint((n) => n + 1);
                break;
              case "reset":
                pending = [];
                seen = Number(frame.id.split(":")[1]);
                setEntries([]);
                setGap(undefined);
                setReset(
                  frame.data.reason === "process_changed"
                    ? "Stresswire restarted. Showing events from the current process."
                    : "The event cursor was reset. Showing events from the current stream.",
                );
                resetData();
                changed = true;
                break;
              case "gap":
                setGap(frame.data);
                setRunHint((n) => n + 1);
                break;
              case "entry":
                if (frame.data.sequence <= seen) break;
                seen = frame.data.sequence;
                pending.push(frame.data);
                if (pending.length > capacity) pending.shift();
                if (frame.data.kind === "configuration_changed") changed = true;
                break;
            }
          });
          if (!signal.aborted) setConnection("disconnected");
        } catch (error) {
          if (
            signal.aborted ||
            (error instanceof APIError && error.status === 401)
          )
            return;
          setConnection(
            error instanceof APIError && error.code === "stream_capacity"
              ? "capacity"
              : "disconnected",
          );
        }
        try {
          await new Promise<void>((resolve, reject) => {
            const onAbort = () => {
              clearTimeout(wait);
              reject(signal.reason);
            };
            const wait = window.setTimeout(() => {
              signal.removeEventListener("abort", onAbort);
              resolve();
            }, delay);
            if (signal.aborted) onAbort();
            else signal.addEventListener("abort", onAbort, { once: true });
          });
        } catch {
          return;
        }
        delay = Math.min(delay * 2, 8000);
      }
    }
    void connect();
    return () => {
      abort.abort();
      clearInterval(timer);
    };
  }, [client, reload, resetData]);
  const retained = useMemo(
    () => retainedEntries(entries, retention.earliest),
    [entries, retention.earliest],
  );
  return { connection, entries: retained, retention, gap, reset, runHint };
}
