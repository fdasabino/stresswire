# Management API v1

The default base URL is `http://127.0.0.1:8082/api/v1`. Connect directly to the numeric listener address and use its exact authority in `Host`, including the port. The CLI uses the private operator bearer. The same-origin application exchanges a short-lived code for a browser credential. See [browser integration](browser-integration.md) for header requirements and [the security model](../SECURITY.md#management-listener) for the trust boundary.

The normative route inventory and representative field schemas are in [OpenAPI 3.1.1](openapi.json). Use the table below for catalog and browser operations. See the [resilience endpoints](resilience-testing.md#api) for targets, suites, runs, evidence and both downloads.

| Method | Path relative to `/api/v1` | Success |
| --- | --- | --- |
| GET | `/health` | 200 with process liveness |
| GET | `/status` | 200 with operating mode, revision, process ID, start time and uptime in seconds |
| GET | `/version` | 200 with executable and API versions |
| GET, POST | `/services` | 200 paged collection or 201 created service |
| GET, PUT, DELETE | `/services/{id}` | 200 with service or committed deletion revision |
| GET, POST | `/scenarios` | 200 paged collection or 201 created scenario |
| GET, PUT, DELETE | `/scenarios/{id}` | 200 with scenario or committed deletion revision |
| POST | `/scenarios/{id}/activate`, `/scenarios/{id}/deactivate` | 200 with committed revision |
| GET | `/config` | 200 with effective startup settings and current catalog |
| GET | `/config/revisions` | 200 with recent revision metadata, newest first |
| POST | `/config/validate` | 200 with a validity result |
| POST | `/config/import` | 200 with committed revision |
| GET | `/config/export` | 200 YAML attachment |
| GET | `/metrics` | 200 with process-local traffic counters |
| GET | `/events` | 200 with recent events and cursors |
| GET | `/events/stream` | 200 with [live SSE](event-stream.md) |
| POST | `/browser/bootstrap` | 201 with an operator-issued single-use code |
| POST, DELETE | `/browser/session` | 201 with a browser credential, or 204 on revocation |

JSON successes use `{"data": ...}`. Errors use `{"error":{"code":"...","message":"..."}}`. Standard HTTP parsing can reject malformed requests before the API can encode an error. Successful catalog creates send a relative `Location` and the new ETag. Configuration and resource reads send the catalog ETag. Management responses use `Cache-Control: no-store`. HEAD is supported for ordinary GET operations. The event stream requires GET.

## Run a saved experiment

1. Read `GET /test-targets`. Validate portable YAML at `POST /test-definitions/validate`, then import via `POST /test-definitions/import`. Review the [example requests](../examples/resilience/README.md).
2. Read `GET /test-suites/{id}` and pass its suite ETag in `If-Match` to `POST /test-suites/{id}/run`. Catalog revisions are separate. On 412 inspect the latest suite before retrying.
3. Follow the returned run ID after 202. If admission was uncertain, reconcile `GET /test-runs?view=summary` first. Continue with `before` set to `next_before` when present.
4. Poll `GET /test-runs/{run}` until terminal, then use its `/report` or `/report/junit` suffix for authenticated downloads. These attachments have no JSON envelope. Read [intent, state and cleanup](reports.md) independently.

## Identifiers and writes

Service and scenario names are stable identifiers within their resource type. They match `[a-z][a-z0-9_-]{0,62}`. PUT is a full replacement and its body name must match the path. Explicitly omit optional properties to use their defaults. Creation and replacement accept the scenario's `enabled` flag. The activation endpoints change only that flag. A service can have one enabled scenario at a time. Delete scenario references before deleting their service. A catalog import can remove both in one revision.

Send the current strong ETag in `If-Match` on all catalog writes. The format is `"rev-<positive decimal>"`. Missing, malformed and stale preconditions return 428, 400 and 412 respectively. A 412 includes the current ETag. Explicit activation states and identical replacements/imports are idempotent on a matching revision. A stale retry returns 412, so fetch or inspect the current configuration before applying the intended change again. Creating an existing identifier, deleting a referenced service, or conflicting activation returns 409. An absent resource returns 404.

## Media and limits

Service and scenario bodies use `application/json`. Duration fields use Go duration strings such as `250ms`. Seeds use signed 64-bit decimal strings to preserve precision. Keys are case-sensitive. Duplicate keys, unknown fields, explicit nulls, invalid UTF-8, nested structures beyond 32 levels, and extra JSON values return 400. Fault constraints and cross-resource validation are in the [configuration reference](configuration.md).

Validation and import accept one `application/yaml` document. YAML input is parsed with the same structural checks as file mode. The supplied document replaces the catalog on import. Validation performs the same configuration checks without requiring a revision or making a write. Exports are authenticated, include the configuration as an attachment, and can contain operator-authored fixture content. Treat them as local configuration data. Catalog request bodies are limited to 1 MiB. Browser bootstrap redemption is limited to 1 KiB. Oversized bodies return 413 and incorrect media types or encodings return 415. Syntactically valid but invalid configuration returns 422, except conflicting activation returns 409.

The management server allows 16 admitted short handlers and four independent streams. It reads headers within 2 seconds and then applies a 5-second socket read and short-operation deadline and a 10-second short-response write deadline. SSE writes use their own per-frame budget. Its header limit is 16 KiB plus Go parser overhead. Capacity and storage errors return a redacted 503. See [persistence and recovery](persistence.md).

## Pagination

- Services and scenarios take `limit` and `offset` in catalog order. Use `next_offset` when present. Restart paging if the ETag changes between pages.
- Revisions take `limit` and an exclusive `before` revision. Omit `before` or send zero to start from the latest. Use `next_before` when present. The last 256 revisions are retained.
- Events take `limit` and an exclusive `after` sequence. Start with zero and continue with the returned `next` cursor. See the [event model](event-model.md) for overflow and restart handling.

Limits default to 50 and accept 1 through 100. Only the documented query parameters are accepted.
