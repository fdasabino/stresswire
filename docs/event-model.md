# Recent events and counters

The proxy records one completion observation per request. The process-local `request_id` is assigned at entry. Each retained event has an independent increasing `sequence` and a UTC recording timestamp. Sequence order reflects event insertion, which can differ from request start order. A request may report an older configuration revision than a change event that was inserted earlier.

| Kind | Content |
| --- | --- |
| `request_completed` | Captured revision, request ID, optional service and scenario IDs, allowlisted method, sanitized route, status, start time, durations, optional fault and final outcome. |
| `configuration_changed` | Committed revision, action and optional resource identifier. This covers service and scenario edits, explicit activation/deactivation and imports. |

The request payload combines completion, fault, upstream failure and cancellation information in one record. `fault` is present when a fault was injected. `upstream_error` reports a genuine upstream failure, including when a latency fault has already been injected. A cancelled request has outcome `cancelled`. HTTP status zero means no final headers were committed. Durations use Go duration strings. A zero upstream duration can also indicate no upstream dispatch. HTTP status does not establish application recovery.

Recent events exclude credentials, headers, query strings, unsanitized request paths, traffic bodies and raw SQL or transport errors. The service and scenario identifiers and route prefixes are operator-authored and must contain no secrets.

## Retention and delivery

Managed mode uses a single 1,024-entry ring shared by traffic and configuration events. When it fills, each new event overwrites the oldest one and increments the cumulative `dropped` count. Event writes use inline slots without allocating a separate payload. Reads copy at most 100 records under a short lock. JSON encoding and socket writes happen after the lock is released, so a slow reader neither pins old entries in the ring nor holds up request completion indefinitely.

A page supplies `earliest`, `latest`, `next`, `dropped` and `capacity`. A cursor older than the retained window resumes with the oldest available record. If `earliest` exceeds `after+1`, the interval between them was overwritten. Cursors and counters reset on restart. Use `process_id` from `/status` to distinguish a restart from overwrite within the same process.

The same ring supports bounded polling and [live SSE](event-stream.md). SSE requests have independent slots and read copied pages without a subscriber queue. Shutdown closes live readers and discards the in-memory ring when the process exits.

Counters are independent of event retention. A latency fault can increment both injected and forwarded counts, and its later upstream failure can also increment upstream errors. File mode retains the Checkpoint A synchronous request logging behavior. Managed mode records events with synchronous request logs disabled by default. When explicitly enabled, synchronous output can still delay a request handler if its sink blocks. No external exporter or traffic history is enabled.


A `test_run_changed` entry carries the run ID, suite ID and new state. Queued and running transitions and durably recorded terminal results use the same bounded sequence as configuration and traffic. Use the run endpoint as the authoritative source for progress and evidence. Private assertion capture does not depend on retention in the public ring.
