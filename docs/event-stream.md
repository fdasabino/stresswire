# Live event stream

Open `GET /api/v1/events/stream` with the CLI bearer or a valid browser session. Browser clients use an authenticated fetch with the headers described in [browser integration](browser-integration.md). The response is UTF-8 SSE with `Content-Type: text/event-stream; charset=utf-8` and `Cache-Control: no-store`. Fetch lets a tab supply the session credential through Authorization. A native EventSource constructor cannot supply the needed custom Authorization header. Responses and event payload shapes are in the [OpenAPI document](openapi.json). [SSE wire format](https://html.spec.whatwg.org/multipage/server-sent-events.html)

## Framing and resume

Each data frame contains one `id`, `event` and JSON `data` line followed by a blank line. The ID is `<process_id>:<sequence>`. Treat it as an opaque string. The identifier before the colon is 32 lowercase hexadecimal digits and matches `GET /status`. Its sequence component is a canonical unsigned decimal. The client resumes *after* the last processed ID using `Last-Event-ID` or `?cursor=`. The header takes precedence when both supplied cursors are valid. Duplicate, malformed or unknown parameters return 400. A new connection with no cursor starts at the current tail.

| Event | Meaning | Client action |
| --- | --- | --- |
| `ready` | Connection accepted. Payload includes process identity and current retention window. The ID is the resume point. | Confirm identity and save the resume point. |
| `request_completed` | The same redacted request entry returned by `GET /events`. | Append once by ID. Use the independent fault and upstream-error fields. |
| `configuration_changed` | The same change entry returned by `GET /events`. | Refresh affected catalog data and ETags. |
| `test_run_changed` | A resilience run changed state. | Refresh persisted run details. |
| `gap` | The requested sequence range was overwritten. It reports inclusive `first_missing` and `last_missing`, plus `earliest`. Its ID is immediately before `earliest`. | Mark missing events and continue with retained entries. Do not treat the gap as a process restart. |
| `reset` | The cursor belongs to a different process or is past the current tail. It precedes `ready` and carries the current tail ID. | Clear incompatible cursors and event-derived charts. Refresh status, counters and config. Reasons are `process_changed` and `cursor_ahead`. |

For initial history, load `GET /events` in pages and record the process identity and last consumed sequence. Open the stream with a cursor for that process and sequence. A reset reports a restart even if the request raced with status or polling. A gap reports any overwrite between polling and subscribing. Deduplicate by process and sequence. Use bounded client retention and reconnect with backoff. Heartbeat comments do not move the cursor.

## Bounds and cancellation

The existing 1,024-entry ring is authoritative. Each stream copies up to 100 entries per batch with a 100 ms poll interval. A stream replays only retained entries. It can encounter gaps during replay if production outpaces consumption. Idle connections receive a heartbeat comment every 10 seconds. At most four streams can run independently of the 16 short API slots. A 503 `stream_capacity` means the client should retry with backoff.

Network writes and JSON encoding occur after the ring lock is released. Each frame has a two-second socket write deadline. Slow connections that exceed the deadline are closed and can reconnect using their last received ID. No subscriber queue or publisher goroutine is created. Disconnect, session expiry, revocation and managed shutdown end the stream and release its slot. A reconnect after a session expires or is revoked receives 401 and requires a new browser session. Counters stay independent of streaming and eviction.
