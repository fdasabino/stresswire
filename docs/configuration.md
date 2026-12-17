# Stresswire configuration

Proxy configuration consists of top-level server, logging, service, and scenario settings. Its strict parser rejects a top-level `version` field. The application target allowlist and resilience suite use their own explicit format versions. [Resilience definitions](resilience-testing.md)

Stresswire reads one YAML mapping. Unknown and duplicate fields, aliases, anchors, merge keys, explicit nulls, additional documents, and malformed values are rejected. The Checkpoint A schema is supported in both operating modes.

File mode requires `start --config` and at least one service. Managed mode is enabled with `start --db` and permits an empty service catalog. Its optional `--config` supplies startup settings and seeds a fresh catalog. Services and scenarios can then be updated through the authenticated control plane. See [configuration ownership](configuration-lifecycle.md) for restart settings and import semantics.

## Server and services

| Field | Default or constraint |
| --- | --- |
| `server.listen` | `127.0.0.1:8080`. Explicit numeric IP and port 1–65535. |
| `server.read_header_timeout` | `5s`. |
| `server.read_timeout` | `30s` including headers and body. |
| `server.write_timeout` | `35s` after headers are read. |
| `server.idle_timeout` | `60s` for idle downstream keep-alives. |
| `server.shutdown_timeout` | `10s` to drain requests. |
| `server.max_concurrent_requests` | 128, configurable from 1 to 1024. Excess requests return 503. |
| `logging.level` | `info`. Accepts `debug`, `info`, `warn`, or `error`. Request events and shutdown counters are logged at info. |
| `services[].name` | Unique identifier matching `[a-z][a-z0-9_-]{0,62}`. |
| `services[].route` | Unique canonical absolute path without a trailing slash, except `/`. Configured routes use URI-unreserved characters and slashes and are limited to 256 bytes. |
| `services[].upstream` | Absolute HTTP or HTTPS URL with host, optional port and base path. Userinfo, query and fragment are forbidden. |
| `services[].timeout` | `10s` for fault evaluation, latency and the upstream exchange. |

Durations use Go duration syntax, must be positive, and cannot exceed 5 minutes. The header timeout must be at most the read timeout. The file is limited to 1 MiB, 128 services, 128 scenarios, and 256 rules per scenario. The listener limits request headers to 64 KiB with Go's parser overhead allowance. The transport limits upstream response headers to 64 KiB and connections to 64 per origin.

Routes match decoded paths case-sensitively on segment boundaries. The longest prefix wins. For the route `/banking` and upstream `https://api.example.test/v1`, both `/banking` and `/banking/` map to `/v1/`. The request `/banking/accounts?limit=2` maps to `/v1/accounts?limit=2`. A root route preserves the service-relative path. Unmatched requests return 404. Dot segments, repeated slashes, raw or escaped backslashes, escaped slashes, and control characters are rejected. Valid path escaping is preserved in the service-relative suffix. Valid query strings preserve their exact encoding and order, including repeated parameters. Malformed query escaping and raw semicolons return 400.

## Scenarios and rules

Each scenario has a unique `name`, a configured `service`, `enabled` (default false), an optional signed 64-bit `seed`, and at least one entry under `rules`. At most one scenario per service can be enabled. A rule has an optional `match` with `method` and `path` and a required `fault`. An omitted or empty match field is a wildcard. Methods compare case-sensitively as uppercase HTTP tokens of at most 32 bytes. Paths compare exactly against the decoded service-relative path, including any trailing slash. Queries are ignored for rule matching.

The first matching rule wins. Its probability defaults to 1 and must be finite and between 0 and 1 inclusive. A probability miss forwards upstream without evaluating later rules. Probabilities 0 and 1 never consume a random draw. With a fixed seed, restart Stresswire and send the same ordered sequence of requests to that scenario to reproduce the decisions. Concurrent requests compete for the same scenario stream and can receive different assignments.

## Faults

| Type | Additional fields | Behaviour |
| --- | --- | --- |
| `http_error` | Required `status` from 400 to 599 | Returns the standard status text as a plain-text error. |
| `latency` | Required positive `duration` up to 5 minutes | Delays before forwarding and stops waiting when the context ends. |
| `rate_limit` | Optional integer `retry_after` in seconds from 0 to 86400, defaults to 1 | Returns 429 with `Retry-After` on each injection. |
| `response_replacement` | Required `status` from 200 to 599, optional `body` and `content_type` | Returns a configured synthetic response, with `text/plain; charset=utf-8` by default. Statuses 204, 205, and 304 require an empty body. |
| `malformed_json` | None | Returns 200 with deliberately invalid JSON and `application/json`. |

Fields specific to other fault types are invalid. Synthetic bodies are limited to 64 KiB. HEAD receives the same status and headers as the corresponding synthetic GET response, with its body omitted. The example uses these same rules. See [the example configuration](../examples/basic/stresswire.yaml).

## CLI validation and standalone tests

Use `stresswire validate --config FILE` for file mode and add `--managed` when validating a bootstrap that may have an empty initial catalog. Supply `--targets FILE --suite-file FILE` to validate references against the startup allowlist and catalog offline. For standalone tests, set `server.listen` to a numeric loopback address with a free port, and configure the application’s dependency URL to point at that listener. The test target allowlist identifies the application itself. It must use a separate listener from Stresswire and the proxied dependencies. [CLI reference](cli.md), [tutorial](first-resilience-test.md)

## State storage and recovery

Keep the SQLite database and its remaining journal, WAL and SHM files together in a private directory. On POSIX, the directory must be private and existing files must be regular and private. Use a user-private ACL on Windows. Do not copy only the main file from a running process and treat it as a complete backup. On startup failure, preserve the original database and sidecars for inspection or restore a consistent backup. Use a fresh private directory when the old state is disposable. [Persistence](persistence.md), [platform compatibility](platform-compatibility.md)
