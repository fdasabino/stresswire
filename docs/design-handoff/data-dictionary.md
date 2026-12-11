# Data dictionary and derived metrics

## Process, configuration and counts

| Display concept | Authoritative source | Semantics |
| --- | --- | --- |
| Total requests | `metrics.total_requests` | Increments on request entry. Includes unrouted and rejected requests. |
| Forwarded requests | `metrics.forwarded_requests` | The proxy attempted upstream dispatch. Some requests after injected delay appear here. |
| Injected faults | `metrics.injected_faults` | Counts every selected fault, including latency. |
| Injected synthetic responses | Retained request events with a non-latency `fault` and final status greater than zero | Context for the observed window only. There is no lifetime synthetic response subtotal. If outcome is `response_interrupted`, headers were committed but response delivery may be incomplete. |
| Injected latency | Retained events with `fault=latency` | May be followed by upstream dispatch, an upstream failure or cancellation. The event records request duration and upstream timing. It does not report the configured delay as its own timing field. |
| Genuine upstream errors | `metrics.upstream_errors` or event `upstream_error` | Includes upstream 5xx, I/O errors, or upstream deadlines classified by the proxy. This can coexist with injected latency. |
| Cancelled requests | `metrics.cancelled_requests` or event outcome `cancelled` | Distinct from service deadline expiry. |
| Current configuration revision | `status.revision`, revision ETag or configuration response | Monotonic within the database. A request event records its captured revision, which may be older than the current revision. |
| Active scenarios | Enabled scenarios from a consistent ETag across the paginated scenario list | Count `enabled: true`, with at most one per service. Independent of whether its rules match or inject. |
| Retained events | Polling `earliest` and `latest` or SSE `ready` metadata | Zero when empty. Otherwise `latest - earliest + 1`. The 1,024 slots include traffic and config events. |
| Overwritten events | `events.dropped` or SSE `ready.dropped` | Cumulative ring overwrites since process start. This is different from any specific subscriber's missing interval. |
| Process uptime | `status.uptime_seconds` with `started_at` and `process_id` | Uptime is sampled monotonic elapsed time. A new ID resets process counters and cursors. |

## Event fields

An event has process-local sequence, UTC recording time `at` and kind. Request events carry request ID, captured revision, optional service and scenario IDs, allowlisted method, sanitized path, status, start time, Go duration strings, optional fault, outcome, forwarded and upstream-error flags. A status of zero means no final headers were committed. `upstream_duration` measures time to upstream response headers or transport failure and can be zero when there was no dispatch. The sanitized path is a configured route plus a redaction marker, not a reconstruction of the request path.

Configuration events carry the published revision, action and optional resource name. Their ordering follows recording order and can be interleaved with completions from a previous revision. Both event shapes appear in the [OpenAPI components](../openapi.json).

## Rates and time windows

- Sample counters with the same `process_id` and divide nonnegative deltas by client-observed elapsed seconds. Drop samples after a process change or if a counter unexpectedly decreases. Total counts can advance before completions are recorded, and the fields can advance independently.
- For live charts, bucket completed events by recording timestamp within a bounded local window. Keep separate series by flags and acknowledge incomplete buckets on overwrite or disconnect. A cancelled request with an injected latency can contribute to both series. Categories are not mutually exclusive and should not be stacked as a percentage of one total.
- Use the SSE ID as an opaque cursor. When deriving a resume cursor from a polling page, pair its sequence with that run's process ID. Use a lossless parser if numeric counters or sequence values exceed JavaScript's safe integer range.
- Persistent time-series data, latency percentiles across the process lifetime, application availability metrics, health scores, resilience scores and recovery statistics are unsupported.
