import type { Entry, Gap, Ready, Reset } from "./api";

export type Frame =
  | { kind: "ready"; id: string; data: Ready }
  | { kind: "reset"; id: string; data: Reset }
  | { kind: "gap"; id: string; data: Gap }
  | { kind: "entry"; id: string; data: Entry };

const maxLine = 64 * 1024;
const cursor = /^[a-f0-9]{32}:(0|[1-9][0-9]*)$/;

export async function readStream(
  response: Response,
  receive: (frame: Frame) => void,
) {
  if (
    !response.body ||
    !response.headers.get("Content-Type")?.startsWith("text/event-stream")
  ) {
    throw new Error("Expected an event stream");
  }
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let pending = "";
  let event = "";
  let id = "";
  let data = "";
  function line(text: string) {
    if (text === "") {
      if (cursor.test(id) && data) {
        const payload = JSON.parse(data);
        switch (event) {
          case "ready":
          case "reset":
          case "gap":
            receive({ kind: event, data: payload, id });
            break;
          case "request_completed":
          case "configuration_changed":
          case "test_run_changed":
            if (payload.kind === event)
              receive({ kind: "entry", data: payload, id });
            break;
        }
      }
      event = "";
      id = "";
      data = "";
    } else if (text.startsWith("id:")) id = text.slice(3).trimStart();
    else if (text.startsWith("event:")) event = text.slice(6).trimStart();
    else if (text.startsWith("data:")) {
      data += (data ? "\n" : "") + text.slice(5).trimStart();
      if (data.length > maxLine) throw new Error("Oversized event");
    }
  }
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) return;
      pending += value;
      let newline: number;
      while ((newline = pending.indexOf("\n")) !== -1) {
        if (newline > maxLine) throw new Error("Oversized stream line");
        line(pending.slice(0, newline).replace(/\r$/, ""));
        pending = pending.slice(newline + 1);
      }
      if (pending.length > maxLine) throw new Error("Oversized stream line");
    }
  } finally {
    await reader.cancel().catch(() => undefined);
    reader.releaseLock();
  }
}

export function retentionCursor(process: string, latest: number) {
  return process + ":" + latest;
}

type EventWindow = Omit<Ready, "process_id" | "capacity"> & {
  capacity: number;
};

export function advanceWindow(
  window: EventWindow,
  received: number,
): EventWindow {
  // A ready frame can advertise a newer tail than the replay currently being consumed.
  if (received <= window.latest) return window;
  return {
    ...window,
    latest: received,
    earliest: Math.max(window.earliest, received - window.capacity + 1, 1),
    dropped: Math.max(window.dropped, received - window.capacity),
  };
}

// Run notifications also consume space in the server ring, even though
// the console uses those notifications only to refresh resilience data.
export function retainedEntries(entries: Entry[], earliest: number) {
  return entries.length && entries[0].sequence < earliest
    ? entries.filter((entry) => entry.sequence >= earliest)
    : entries;
}
