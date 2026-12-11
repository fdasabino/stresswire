import assert from "node:assert/strict";
import { test } from "node:test";

import { advanceWindow, readStream, retentionCursor } from "../src/stream.ts";

const processID = "f".repeat(32);
const cursor = sequence => retentionCursor(processID, sequence);
const frame = (type, sequence, value) =>
  `id: ${cursor(sequence)}\r\nevent: ${type}\r\ndata: ${JSON.stringify(value)}\r\n\r\n`;

function response(chunks) {
  const encoder = new TextEncoder();
  return new Response(new ReadableStream({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoder.encode(chunk));
      controller.close();
    },
  }), { headers: { "Content-Type": "text/event-stream; charset=utf-8" } });
}

test("decodes split frames, heartbeats, and bounded replay markers in order", async () => {
  const stream = [
    frame("reset", 1, { process_id: processID, reason: "process_changed" }),
    frame("ready", 1, { process_id: processID, earliest: 1, latest: 1, capacity: 1024, dropped: 0 }),
    ": heartbeat\r\n\r\n",
    frame("gap", 3, { first_missing: 2, last_missing: 3, earliest: 4 }),
    frame("configuration_changed", 4, {
      kind: "configuration_changed", sequence: 4, change: { revision: 3, action: "service_deleted", resource: "démo" },
    }),
    frame("request_completed", 5, {
      kind: "request_completed", sequence: 5, request: { fault: "latency", upstream_error: true },
    }),
    frame("test_run_changed", 6, {
      kind: "test_run_changed", sequence: 6, run: { run_id: 17, suite: "example", state: "inconclusive" },
    }),
  ].join("");
  const raw = new TextEncoder().encode(stream);
  const chunks = new ReadableStream({
    start(controller) {
      for (let i = 0; i < raw.length; i++) controller.enqueue(raw.subarray(i, i + 1));
      controller.close();
    },
  });
  const received = [];
  await readStream(new Response(chunks, { headers: { "Content-Type": "text/event-stream" } }), value => received.push(value));
  assert.deepEqual(received.map(value => [value.kind, value.id]), [
    ["reset", cursor(1)], ["ready", cursor(1)], ["gap", cursor(3)], ["entry", cursor(4)], ["entry", cursor(5)], ["entry", cursor(6)],
  ]);
  assert.equal(received[3].data.change.resource, "démo");
  assert.deepEqual(received[4].data.request, { fault: "latency", upstream_error: true });
  assert.equal(received[5].data.run.state, "inconclusive");
});

test("rejects oversized frames and never dispatches an incomplete last frame", async () => {
  const frames = [];
  await readStream(response([frame("gap", 2, { first_missing: 1, last_missing: 2, earliest: 3 }).slice(0, -2)]),
    value => frames.push(value));
  assert.deepEqual(frames, []);
  await assert.rejects(() => readStream(response(["data: " + "x".repeat(65536)]), () => {}),
    /Oversized stream line/);
});

test("replayed events do not move the advertised retention tail backwards", () => {
  const ready = { earliest: 3, latest: 6, dropped: 2, capacity: 4 };
  assert.deepEqual(advanceWindow(ready, 3), ready);
  assert.deepEqual(advanceWindow(ready, 8), { earliest: 5, latest: 8, dropped: 4, capacity: 4 });
  assert.deepEqual(advanceWindow({ earliest: 0, latest: 0, dropped: 0, capacity: 4 }, 1),
    { earliest: 1, latest: 1, dropped: 0, capacity: 4 });
});
