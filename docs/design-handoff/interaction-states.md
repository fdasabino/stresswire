# Interaction states

| State | Evidence | Expected interaction |
| --- | --- | --- |
| First connection | No tab session yet | Show the operator bootstrap workflow. Keep protected actions unavailable. |
| Bootstrap pending | User has requested or pasted a code | Explain that it is single-use and expires after two minutes. Keep it out of navigation state and clear it after submission. |
| Bootstrap invalid or expired | 401 `invalid_bootstrap` | Allow a new code. Use the same error treatment for invalid, replaced, or consumed codes. |
| Browser rejected | 403 | Explain that the app and API must use the exact numeric loopback origin. A different loopback port is also a different origin. |
| Session limit | 503 `session_capacity` | Offer retry after a session is ended or the operator revokes sessions. |
| Session expired or revoked | 401 `invalid_session`, or stream closes and reconnect returns 401 | Clear the in-memory credential and stop protected requests. Return to the bootstrap workflow. |
| Loading | Awaiting the status or resource request | Distinguish loading from no data. Keep actions requiring the loaded revision unavailable. |
| Empty catalog, history or traffic | Successful page with no entries | Identify which resource is empty. The durable catalog can contain zero services. A new process can have no traffic yet. |
| Disabled scenario | `enabled: false` | Show the saved definition. Activation is available after validation and precondition checks. |
| Disabled action | Missing session, no editable resource, invalid draft or required state still loading | Explain the dependent constraint. An unavailable action does not imply a failed backend command. |
| Mutation pending | Request sent without a result yet | Avoid duplicate submissions. If the connection drops, verify the current revision and resource before retrying. |
| Validation error | 400, 413, 415 or 422 with structured code and message | Keep editable input. Surface the known error near the operation. Messages can include an indexed YAML field and are not a structured field-pointer API. |
| Activation or deletion conflict | 409 | Show the conflicting active scenario or referencing relationships based on a refreshed catalog. |
| Stale revision | 412 `stale_revision` with current ETag | Keep the unsaved draft, fetch the current resource and reconcile differences before retrying. Never silently retry a mutation with a new ETag. |
| Loading next page | Known catalog/revision/event cursor | Continue within the same resource view. Restart resource pagination if the catalog ETag changes. |
| Stream connecting | Authenticated fetch awaiting `ready` | Keep retained history readable and mark live updates as pending. |
| Disconnected | Stream ends or fetch fails | Retain already received entries, mark them as stale, reconnect with bounded backoff and the last processed ID. |
| Stream capacity | 503 `stream_capacity` | Show that live stream slots are full. Back off or refresh bounded polling. |
| Retention gap | `gap` frame or polling earliest is greater than the expected sequence | Mark the missing inclusive range and resume at the next retained event. Keep same-process counters. |
| Process reset | Status process ID changes, or SSE sends `reset` | Clear incompatible cursors and chart samples. Refetch catalog, telemetry, and status. Browser auth may also need a fresh code. |
| Generic fault or overload | Redacted 503, service unavailable, or unrelated fetch failure | Offer a safe read retry. Maintain pending edit state and use the observed API error code. |

Treat configuration events as invalidation hints. An event records what was committed, but a later revision may already be available when the application refreshes.
