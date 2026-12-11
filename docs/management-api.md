# Management API v1

The default base URL is `http://127.0.0.1:8082/api/v1`. Every operation requires a bearer credential from the private token file. Connect directly to the numeric listener address and use its exact authority in `Host`, including the port. Requests with browser Origin or Fetch Metadata headers are rejected. The proxy uses its own listener. See the [security model](../SECURITY.md#management-listener) and [runnable example](../examples/managed/README.md).

The normative route inventory and representative field schemas are in [OpenAPI 3.1.1](openapi.json). The Go contract test exercises all 22 operations against a temporary SQLite database, including authentication, response status, headers, media types and payload shapes.

| Method | Path relative to `/api/v1` | Success |
| --- | --- | --- |
| GET | `/health` | 200 with process liveness |
| GET | `/status` | 200 with operating mode, revision and process start time |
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

JSON successes use `{"data": ...}`. Errors use `{"error":{"code":"...","message":"..."}}`. Standard HTTP parsing can reject malformed requests before the API can encode an error. Successful creates send a relative `Location` and the new ETag. Configuration and resource reads send the catalog ETag. Management responses use `Cache-Control: no-store`. HEAD is supported wherever GET is supported.

## Identifiers and writes

Service and scenario names are stable identifiers within their resource type. They match `[a-z][a-z0-9_-]{0,62}`. PUT is a full replacement and its body name must match the path. Explicitly omit optional properties to use their defaults. Creation and replacement accept the scenario's `enabled` flag. The activation endpoints change only that flag. A service can have one enabled scenario at a time. Delete scenario references before deleting their service. A catalog import can remove both in one revision.

Send the current strong ETag in `If-Match` on all catalog writes. The format is `"rev-<positive decimal>"`. Missing, malformed and stale preconditions return 428, 400 and 412 respectively. A 412 includes the current ETag. Explicit activation states and identical replacements/imports are idempotent on a matching revision. A stale retry returns 412, so fetch or inspect the current configuration before applying the intended change again. Creating an existing identifier, deleting a referenced service, or conflicting activation returns 409. An absent resource returns 404.

## Media and limits

Service and scenario bodies use `application/json`. Duration fields use Go duration strings such as `250ms`. Seeds use signed 64-bit decimal strings to preserve precision. Keys are case-sensitive. Duplicate keys, unknown fields, explicit nulls, invalid UTF-8, nested structures beyond 32 levels, and extra JSON values return 400. Fault constraints and cross-resource validation are in the [configuration reference](configuration.md).

Validation and import accept one `application/yaml` document. YAML input is parsed with the same structural checks as file mode. The supplied document replaces the catalog on import. Validation performs the same configuration checks without requiring a revision or making a write. Exports are authenticated, include the configuration as an attachment, and can contain operator-authored fixture content. Treat them as local configuration data. Bodies are limited to 1 MiB. Oversized bodies return 413 and incorrect media types or encodings return 415. Syntactically valid but invalid configuration returns 422, except conflicting activation returns 409.

The management server allows 16 admitted handlers, reads headers within 2 seconds, has a 5-second socket read and operation deadline, and a 10-second write deadline. Its header limit is 16 KiB plus Go parser overhead. Capacity and storage errors return a redacted 503. See [persistence and recovery](persistence.md).

## Pagination

- Services and scenarios take `limit` and `offset` in catalog order. Use `next_offset` when present. Restart paging if the ETag changes between pages.
- Revisions take `limit` and an exclusive `before` revision. Omit `before` or send zero to start from the latest. Use `next_before` when present. The last 256 revisions are retained.
- Events take `limit` and an exclusive `after` sequence. Start with zero and continue with the returned `next` cursor. See the [event model](event-model.md) for overflow and restart handling.

Limits default to 50 and accept 1 through 100. Only the documented query parameters are accepted.
