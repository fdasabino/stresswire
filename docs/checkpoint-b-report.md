# Checkpoint B completion report

Verified on 11 December 2026.

## Executive summary

Checkpoint B adds an authenticated loopback management API, SQLite-backed service and scenario storage, atomic runtime configuration publication, and bounded, redacted event retrieval. File-mode YAML and the Checkpoint A proxy and fault semantics continue to work. A managed operator can create or edit a scenario, activate it without a restart, inspect its effects, and recover the committed state after restarting the executable.

## Architecture and API

`internal/management` serves 22 operations under `/api/v1` on a separate numeric loopback listener. `internal/control` validates catalog changes and publishes prepared snapshots. `internal/storage` owns SQLite and migrations. The proxy uses its existing request pipeline and one atomic snapshot load per request. It shares the transport, admission slots and counters across revisions. It has no dependency on management or SQLite. Direct package imports were checked with `go list`.

| Area | Implemented operations |
| --- | --- |
| System | Health, status and version |
| Services | List, create, get, replace and delete |
| Scenarios | List, create, get, replace, delete, activate and deactivate |
| Configuration | Get, revision history, validate, import and YAML export |
| Observability | Process-local metrics and bounded recent events |

The management API and OpenAPI contract define JSON shapes, bounds, resource identifiers, revision headers and status codes. See the [API reference](management-api.md), [OpenAPI contract](openapi.json) and [control-plane ADR](adr/0002-managed-control-plane.md).

## Persistence, transactions and concurrency

Selected `modernc.org/sqlite` v1.64.0 with embedded SQLite 3.54.1. The BSD-licensed driver uses `database/sql`, supports the project's primary host architectures and builds without CGO. The ADR compares native CGO and other CGO-free drivers. SQLite runs with one persistent connection, exclusive WAL mode, foreign keys, FULL synchronous commits, a busy timeout, automatic checkpoints, a 16 MiB page-count limit and the newest 256 revision entries. Startup applies migration 1 transactionally. The catalog tables store services, scenarios, activation and ordered rules. Traffic and credentials remain outside SQLite. [SQLite ADR](adr/0003-sqlite-driver.md), [persistence reference](persistence.md)

Writes require a matching `If-Match` ETag and are serialized. The controller validates the whole proposed catalog and prepares the runtime routes before committing SQLite. It publishes only after a successful or confirmed commit. If the commit outcome cannot be established, the process drains both listeners and recovers from SQLite on restart. The on-disk transaction and in-memory publication are separate operations. In-flight requests finish with their captured route and scenario even after deletion. Unrelated edits preserve seeded streams and counters. Editing, reactivating or changing a scenario's seed resets its stream. [Configuration lifecycle](configuration-lifecycle.md)

## Security and events

Every management operation checks the peer, exact Host, Origin and Fetch Metadata policy, and a 256-bit bearer credential. Credentials are generated locally and stored in a private file. The API rejects unauthorised commands, has no CORS allow policy, enforces input, deadline and concurrency limits, and emits redacted errors. Import uses the same service destination and TLS safeguards as file mode. Export is privileged and can include operator-authored synthetic response configuration. [Threat model](../SECURITY.md)

Managed mode retains up to 1,024 redacted request and configuration events. Clients poll up to 100 records per page using a process-local sequence. New events overwrite old records and increment an overflow counter. Slow consumers hold only their copied page. Event inserts use inline slots, and counters are independent of retention. The same completion record can report injected latency and a genuine upstream failure. [Event model](event-model.md)

## Test results

| Check | Result |
| --- | --- |
| Checkpoint A baseline | The archived `checkpoint-a` tree passed `make verify`, `make workload`, and `make benchmark` as the Checkpoint A baseline. The original 10,000-request fixture measured 27,262 req/s and 1.027 ms p95 on this machine. |
| Module integrity and formatting | `go mod verify`, `go mod tidy -diff`, `make fmt-check` and `go vet` passed. |
| `make verify` | Exit 0. Unit, integration, race, three fuzz targets, and executable build passed. The loopback integration package completed in 1.300 s and in 4.604 s with the race detector. |
| OpenAPI | Contract test passed for all 22 operations. Covers bearer challenge, representative payloads, response schema shapes, status, media types, required headers and references. |
| Fuzz smoke | YAML parser 21,987 cases, HTTP target parser 540,072 cases, management JSON parser 82,535 cases in the observed run. All three passed. |
| CGO-free managed smoke | Exit 0. Unauthenticated health returned 401. Accounts returned 200 before activation, 503 after activation and 200 after deactivation. The real upstream 503 was separately attributed. Revision 4 survived graceful restart and active revision 5 survived forced termination. |
| `make vuln` | Exit 0 with govulncheck v1.10.0. No vulnerabilities were reported during the source scan. |
| `make benchmark` and pprof | Exit 0. Three timing and allocation samples per benchmark and a separate proxy allocation profile. |
| Commit recovery checks | The storage race suite verifies confirmed commits, confirmed rollbacks, an unexpected durable revision and a simulated unfinished transaction on the SQL connection. |

## Benchmark comparison

Measurements were taken on an Apple M5, macOS 27.2.1 (26B131), darwin/arm64, Go 1.27.5, `GOMAXPROCS=10`, with synthetic loopback traffic. Benchmarks report the median of three one-second samples. Per-request logs were disabled except in the log-specific event benchmark. Application or upstream workload characteristics can change these results.

| Proxy fixture | Time per request | Throughput | Bytes/op | Allocations/op |
| --- | ---: | ---: | ---: | ---: |
| A · forwarding | 62.524 µs | 15,994 req/s | 46,572 | 156 |
| B · forwarding, counters | 66.486 µs | 15,041 req/s | 46,588 | 156 |
| B · forwarding, counters and ring | 63.340 µs | 15,788 req/s | 46,684 | 156 |
| A · concurrent | 27.576 µs | 36,264 req/s | 47,908 | 157 |
| B · concurrent, counters | 28.061 µs | 35,637 req/s | 47,949 | 157 |
| B · concurrent, counters and ring | 32.705 µs | 30,576 req/s | 48,914 | 157 |

With the ring disabled, the concurrent forwarding benchmark was 1.7% below the A baseline. Enabling retention reduced concurrent throughput another 14.2% in the measured fixture. It adds a shared ring lock, timestamp and bounded memory copy at completion. The benchmark measures the combined overhead of retention and concurrent HTTP handling. The sequential runs had overlapping throughput ranges when comparing the two B variants. Treat these numbers as fixture-specific measurements.

| Isolated benchmark | Median | Bytes/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Counters | 3.852 ns | 0 | 0 |
| Counters plus full event ring | 49.01 ns | 0 | 0 |
| Full event ring plus synchronous JSON logging to a discard sink | 899.5 ns | 1,184 | 2 |
| Atomic snapshot publication | 1.715 ns | 0 | 0 |
| Prepare and publish a one-service snapshot | 128.4 ns | 616 | 8 |
| Commit one service and one scenario through the controller | 139.14 µs | 51,646 | 372 |
| Rule evaluation, A → B | 46.28 → 46.52 ns | 0 | 0 |
| Seeded fault selection, A → B | 10.56 → 10.79 ns | 0 | 0 |

The allocation profile attributed 785.03 MB (68.13% of sampled allocation space) to Go’s `httputil.ReverseProxy.copyBuffer`. The standard library allocates a 32 KiB streaming copy buffer when no buffer pool is configured. This checkpoint preserved streaming behavior and left the buffer policy unchanged.

### Asserted 10,000-request workloads

The original repeated workload hit macOS ephemeral-port exhaustion in file and managed mode. The test HTTP client now retains one idle connection per worker. The comparison below applies the same test-only adjustment to a temporary archive of `checkpoint-a`. Each mode ran three times with 16 workers and an identical request mix. The workload and race rerun passed after the fixture change.

| Workload | Median throughput | Median p50 | Median p95 | Median p99 | Throughput range |
| --- | ---: | ---: | ---: | ---: | ---: |
| A · file mode, comparable pool | 32,576 req/s | 493 µs | 818 µs | 1.029 ms | 29,773–32,974 req/s |
| B · file mode | 29,785 req/s | 522 µs | 891 µs | 1.117 ms | 29,169–30,203 req/s |
| B · managed mode with concurrent commits | 35,591 req/s | 427 µs | 732 µs | 924 µs | 35,231–35,838 req/s |

Every comparable run asserted 10,000 requests, 9,221 forwards, 779 injected responses, 2,500 genuine upstream errors and zero cancellations. All ten unrelated managed edits committed during each managed run. The event ring observed 10,010 entries and accounted for 8,986 overwrites in each managed run. The managed fixture uses an additional service and interleaves with file-mode runs. The throughput ordering differs from the isolated forwarding benchmarks, so these samples establish correctness under load and describe observed fixture performance.

## Known limitations and technical debt

- Revision history stores metadata for the newest 256 commits. Historical configuration bodies and rollback are outside this model. Each accepted write replaces the small bounded catalog in SQLite. A future change should measure realistic larger catalogs before introducing incremental persistence.
- Release verification covered a CGO-free build and actual execution on macOS/arm64. The driver supports other targets, but Windows ACLs, Linux/Windows runtime behavior, and packaging were not locally validated. Go advisory scanning does not replace tracking security updates in embedded SQLite.
- The smoke test verifies forced termination after an acknowledged commit. The interval between SQLite commit and publication, and a disk device failure during commit, remain untested. The controller treats an unresolved outcome as a fatal process condition and reconstructs the committed revision on startup.
- Recent events and counters reset on restart. The event ring uses a shared mutex, and polling copies bounded pages. SSE, browser sessions, and a graphical interface are Checkpoint C work. Synchronous request logging remains available and can delay handlers on a slow sink.
- The management listener uses local HTTP and a single operator token. The local user account, private configuration, filesystem and DNS are trusted. Reproducing seeded assignment under arbitrary concurrent scheduling remains outside the guarantee.

## Local startup

In one terminal run `go run ./examples/basic`. In another run `make run-managed`. The latter builds the executable, opens the proxy on 8080, opens the management listener on 8082, and stores state under `.stresswire/` by default.

```sh
printf 'Authorization: Bearer %s\n' "$(cat .stresswire/management.token)" |
  curl --noproxy '*' -fsS --header @- http://127.0.0.1:8082/api/v1/services

curl --noproxy '*' -i http://127.0.0.1:8080/banking/accounts
```

See the [managed example](../examples/managed/README.md) for scenario creation, activation, traffic, events, deactivation and restart. Use `make smoke-managed` for the asserted automated flow. The [file example](../examples/basic/README.md) still uses `make run`.

## Git, tooling and CI

The supplied repository already had a clean Checkpoint A commit `56fd5e6`, local tag `checkpoint-a`, and `feature/checkpoint-b` checked out from that commit. Checkpoint B was prepared on that branch. Existing history and the provisional module path were preserved. No Git remote is configured, so hosted GitHub Actions execution is outstanding. The workflow retains its pinned actions and adds a module tidy check and CGO-free managed smoke test. Local verification ran the equivalent commands.

The six Stresswire project skills were applied. No dedicated installed Go skill was found. Graphify 0.9.64 produced a local code-only graph, and RTK 1.3.0 shortened exploratory reads. Mainline v0.5.1 reported `not_initialized` during preflight. Existing Git metadata was preserved and the optional Mainline integration remains uninitialised.

## Acceptance criteria

| Criterion | Status | Evidence |
| --- | --- | --- |
| Preserve all Checkpoint A functionality | Verified | Archived baseline, unchanged proxy and fault acceptance tests, and three repeated file workloads. |
| Existing and new tests pass | Verified | `make verify` and fresh targeted race and workload reruns after the final changes. |
| Functional and documented management API | Verified | All 22 operations exercised against [OpenAPI](openapi.json). |
| SQLite migrations and restart recovery | Verified | Fresh schema, exclusive ownership, rollback and error outcome tests, clean restart at revision 4, forced termination recovery at revision 5. |
| Dynamic service and scenario management | Verified | Management CRUD and live service update/deletion tests. |
| Scenario activation and deactivation without restarting | Verified | Managed smoke and seeded traffic integration test. |
| In-flight requests retain a consistent view | Verified | A held upstream request finishes with revision 1 after the route has moved and the service has been deleted. |
| Invalid writes preserve active and persisted state | Verified | Semantic validation, foreign-key rollback, closed database and interrupted transaction checks. |
| No silent concurrent overwrite | Verified | Ten concurrent mutations with one ETag yielded one success and nine 412 responses. |
| Unrelated writes preserve runtime state | Verified | Sequential seeded comparison and ten unrelated commits per managed workload. |
| Management security boundary | Verified | Loopback bind, bearer, Host, peer, browser-origin, body limit, restricted export and redaction tests. |
| Bounded events and independent counters | Verified | 1,024-event retention tests and 8,986 asserted overwrites per managed workload. |
| Slow readers do not indefinitely block traffic | Verified | A blocked HTTP event writer did not stop ring writes or overwrite accounting. |
| Race detection | Verified | Full package run and fresh targeted race reruns for storage, management, ring and workloads. |
| Vulnerability scanning | Verified | Pinned govulncheck ran with no reported vulnerabilities. |
| Performance regressions measured and documented | Verified | Baseline, comparable workloads, loopback and isolated benchmarks, allocation profile. |
| End-to-end managed example | Verified | CGO-free build, real HTTP calls, traffic attribution and restart assertions. |
| Docs describe implemented behavior | Verified | API contract exercise, startup command checks and local link review. |
| Hosted GitHub Actions | Outstanding | Workflow parsed and local equivalents passed. An authorised remote is unavailable. |
| Cross-platform runtime and commit-window fault injection | Implemented, partially verified | Local execution covered macOS/arm64 and forced termination after acknowledged commit. Other platforms and the exact commit-to-publication interval remain untested. |
| UI, SSE, persistent traffic history and deployment | Outside Checkpoint B | Deferred to later checkpoints where applicable. |

## Recommended next steps for Checkpoint C

- Decide how the embedded UI reaches the authenticated control plane. Update the origin and browser credential model explicitly before enabling browser access.
- Add a bounded SSE transport with a process identity, cursor recovery, disconnect cleanup, and a tested slow-client policy. Keep it outside the data plane.
- Build the UI against the OpenAPI contract and show configuration conflicts, injected faults, genuine upstream errors, and gaps caused by event retention.
