# Frontend API contract

Use the [OpenAPI document](../openapi.json) as the authoritative JSON request and response schema. [Management API](../management-api.md) lists the implemented operations, response codes, constraints and pagination. [Browser integration](../browser-integration.md) covers the credential lifecycle and [live streaming](../event-stream.md) defines SSE framing and reconnection. These documents apply to the embedded harness and the future application.

| Consumer task | Operation | Shape and important response metadata |
| --- | --- | --- |
| Start or end browser access | Operator `POST /browser/bootstrap`, browser `POST /browser/session`, `DELETE /browser/session` | Bootstrap issue, redemption and browser session schemas. Revocation returns 204. Only the operator can mint codes. |
| Read process state or version | `GET /health`, `GET /status`, `GET /version` | Liveness, mode, revision, process ID, start time and uptime, version and API version. Status includes ETag. |
| List dependencies and scenarios | `GET /services`, `GET /scenarios` | Offset pages. Restart when the ETag changes between pages. |
| Manage a single resource | `POST /services`, `POST /scenarios`, `GET/PUT/DELETE /services/{id}`, `GET/PUT/DELETE /scenarios/{id}` | Service and Scenario schemas. Creates return 201, Location and ETag. Replacement sends the same resource name. Deletes return revision metadata. |
| Change activation | `POST /scenarios/{id}/activate`, `POST /scenarios/{id}/deactivate` | Empty body, current ETag, committed revision and ETag. Activation is exclusive per service. |
| Inspect or transfer configuration | `GET /config`, `GET /config/revisions`, `POST /config/validate`, `POST /config/import`, `GET /config/export` | Config schema and newest-first revision pages. Validate/import accept `application/yaml`. Export returns an authenticated YAML attachment. |
| Inspect traffic and changes | `GET /metrics`, `GET /events`, `GET /events/stream` | Monotonic process counters, bounded polling and live stream frames. Treat the process ID and cursor separately from the configuration revision. |

Paths are relative to `/api/v1`. JSON successes wrap `data`. Errors wrap `error.code` and `error.message`. Standard HTTP protocol rejections can occur before JSON routing. Redirects and incoming general preflights are not a browser API integration mechanism. The browser sends the explicit session header, exact browser fetch context and custom marker. Auth failures use 401 or 403. A native EventSource cannot attach the credential header.

The durable revision ETag is global across the catalog. Every catalog mutation requires a single strong `If-Match` with the last known `"rev-N"`. A 412 includes the newer ETag. Use the current view and user intent to reconcile conflicts. Duplicate names, referenced service deletion and conflicting activation can produce 409. Name uniqueness is scoped to resource type, and pre-existing scenarios may refer to a service even when disabled.

JSON resource properties are case-sensitive and reject unknown keys and explicit nulls. Durations use Go duration strings. A deterministic seed is a signed 64-bit decimal string. Fault variants declare their own required and optional fields. YAML validation accepts one strict mapping and applies runtime constraints before import.

Rule order is semantic. The first matching rule is the only rule evaluated for injection. When its probability check misses, the request proceeds upstream. Empty method or path matches are wildcards. HTTP error, latency, rate limit, response replacement and malformed JSON each have different fields. Rate limit models an injected response and optional `Retry-After` delay hint in seconds. Use the [configuration reference](../configuration.md#faults) for field bounds, default values and restrictions on status and body combinations.

The [fixture file](synthetic-fixtures.json) contains standalone synthetic samples and stream frames validated against the current schemas. It contains no successful credential responses. A future TypeScript build can generate types from OpenAPI rather than maintaining a second hand-written model. See [ADR 0004](../adr/0004-browser-sessions-and-streaming.md).
