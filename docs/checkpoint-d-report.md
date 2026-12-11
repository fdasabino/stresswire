# Checkpoint D · Resilience testing and assertions

Stresswire can run revisioned test suites against preconfigured applications, apply isolated dependency faults, evaluate explicit assertions and export JSON reports. Tests exercise the application independently of its proxied dependencies. The example demonstrates that the same injected HTTP error can accompany a passed test or a failed assertion. [Resilience runner](resilience-testing.md), [local example](../examples/resilience/README.md)

## Architecture and decisions

- Managed mode reads named application destinations from a separate startup allowlist. Portable YAML definitions select identifiers and relative paths. The executable shares the existing process and SQLite database.
- Each run captures the definition and catalog revisions, then compiles private snapshots for baseline and fault phases. Test activation never changes the operator’s configuration. An application opts in to observed proxy calls by propagating a per-step capability. The proxy consumes that header and prevents stale values from rejoining traffic.
- The private observation buffer is bounded independently of the public event ring. Assertions distinguish application responses, selected faults, genuine upstream transport errors and missing evidence. Live counts are attributed proxy completions, with no inferred retry sequences.
- Migration 2 retains current suites, 64 revision snapshots and 64 run reports, with a 48 MiB database page ceiling. The admission transaction checks the expected suite revision and reserves the only active slot. The runner persists bounded step progress, with interrupted work reconciled at startup.
- Authenticated API operations cover discovery, suite and test editing, YAML validation and transfer, single-case and suite execution, cancellation, progress, history and JSON report export. The OpenAPI version is 1.2.0 under the existing API prefix. Lifecycle frames supplement the persisted reporting API. [ADR 0006](adr/0006-isolated-resilience-runs.md), [OpenAPI](openapi.json)

## Baseline and Git

Checkpoint C is preserved at local tag `checkpoint-c` on commit `710efc9`. Checkpoint D is local on `feature/checkpoint-d`. The Checkpoint C verification record and desktop smoke output were reviewed before changes. The archived commit passed a fresh `make verify` and `make web-verify`. The latter was rerun with copied dependencies after a symlink introduced different source paths into the Vite manifest. Checkpoint C browser, managed smoke and loopback performance results are from its completion run. [Checkpoint C report](checkpoint-c2-report.md)

## Verification

Go 1.27.5, macOS 27.2.1 / arm64, Apple M5, Node 26.7.0 and headless Chrome 159.0.8154.59 were used for the local suite.

| Criterion | Evidence |
| --- | --- |
| Passing and deliberately failing application tests | `make smoke-resilience` exited 0. Both recorded the injected fault and successful recovery. The deliberately failing test observed application status 200 against its expected 503. The live operator scenario stayed disabled. |
| Assertions and attribution | Runner, scope and transport tests cover explicit JSON and status assertions, absent correlation, observation overflow, stale scope tokens, conflicting admissions, bounded response reads, untrusted TLS and redirect rejection. Reports were checked for secret query markers, response material and capability leakage. |
| Ownership, cancellation and recovery | Race-checked runner tests cover concurrent catalog publication, cancellation, deadlines and terminal write failure. Storage tests start with a schema 1 catalog, reopen a database with an unfinished run and verify recovery without catalog mutation. |
| Persistence and history | Verified rollback under a forced SQLite error, stale revisions, delete and recreate without revision reuse, and bounded history. |
| API contract | Exercised all 20 added operations, including authentication and success/error payload shapes. Regenerated the frontend types and passed frontend type checking, stream tests and reproducible asset comparison. |
| Existing verification | `make verify` exited 0, including race detection and six fuzz targets. The new suite parser fuzz run executed 1,265 cases. |
| Existing local workflows | `make smoke-browser` and the CGO-free managed smoke passed. The managed smoke exercised injection, genuine upstream error attribution and restart recovery. |
| Vulnerability scan | govulncheck v1.10.0 exited 0 with no reported vulnerabilities. No dependencies were added. |
| Design handoff | Workflow and screen inventory cover editing, execution, evidence, history, reports and partial states. Production screens await separate design review. [Resilience testing handoff](design-handoff/resilience-testing.md) |

## Performance

Both 10,000-request D workloads passed. Each asserted 9,221 forwards, 779 injected responses, 2,500 genuine upstream errors and zero cancellations. The managed run also asserted ten concurrent configuration edits and 8,986 ring overwrites. The workloads use 16 workers with `GOMAXPROCS=10` and per-request logging disabled.

| Workload | C throughput | D throughput | C p95 | D p95 |
| --- | ---: | ---: | ---: | ---: |
| File mode | 30,398 req/s | 26,753 req/s | 956 µs | 1.238 ms |
| Managed mode with concurrent commits | 38,334 req/s | 36,086 req/s | 776 µs | 887 µs |

| Concurrent TCP forwarding | C req/s | D median req/s | D median bytes/op | D median allocs/op |
| --- | ---: | ---: | ---: | ---: |
| Counters only | 24,724 | 29,898 | 49,151 | 158 |
| Retention, zero subscribers | 33,508 | 37,088 | 47,625 | 156 |
| One SSE subscriber | 34,385 | 39,279 | 47,047 | 156 |
| Four SSE subscribers | 30,196 | 37,520 | 47,134 | 158 |

D benchmark figures are medians of three one-second loopback samples. The C columns show its recorded single samples from the same host class and fixtures. The workload and benchmark observations varied in different directions. One workload sample per mode does not establish a regression trend. The full-ring recorder measured 51.20 ns/op with zero allocations in D.

A separate same-session comparison used the C archive and D in-process synthetic-response fixture with HTTP streams over memory pipes. Both ran three one-second samples. Allocations remained at 20 per operation in every case.

| Subscribers | C median ns/op | D median ns/op |
| --- | ---: | ---: |
| 0 | 896.7 | 948.5 |
| 1 | 881.0 | 885.8 |
| 4 | 897.7 | 885.5 |

The no-subscriber median was 5.8% higher in this fixture, with overlapping sample ranges. The D proxy performs an extra capability check before selecting its snapshot. The measurement combines that and the rest of the response path. It does not isolate a cause or measure upstream network forwarding.

## Limits and follow-up

Application code must carry the capability on the relevant dependency paths. The runner cannot guarantee that the application propagated it on every call, undo side effects, or prove production recovery from a passing local test. An absent, truncated or unfinished capture can make a result inconclusive. The runner starts one test execution at a time and sends one application request per request step.

JUnit XML is deferred until the CI integration design can choose an explicit mapping for inconclusive and cleanup-required outcomes. Hosted CI remains outstanding because this local checkout has no configured remote.
