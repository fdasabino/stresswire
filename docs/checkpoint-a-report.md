# Checkpoint A completion report

Verified on 11 December 2026.

## Executive summary

Checkpoint A passed its local acceptance criteria. The Stresswire executable streams traffic to configured HTTP and HTTPS dependencies, applies five pre-upstream fault types, and records redacted request outcomes and process-local counters. The test suite passed with the race detector. The asserted workload completed 10,000 synthetic loopback requests and matched all expected outcomes. Hosted GitHub Actions execution remains unverified.

## Implemented functionality

- Strict YAML startup validation for listener settings, services, routes, scenarios, rules, probabilities, seeds, and logging. Errors identify the invalid setting or indexed entry.
- Explicit reverse proxy with longest segment-prefix routing, upstream base-path rewriting, HTTP and verified HTTPS forwarding, standard hop-by-hop handling, connection reuse, bounded headers and concurrency, cancellation, and graceful shutdown.
- HTTP errors, context-aware latency, synthetic 429 responses with `Retry-After`, configurable replacement responses, and malformed JSON. The first matching rule controls probability. Synthetic responses bypass upstream dispatch.
- Local JSON telemetry with process-local IDs, service and scenario IDs, allowlisted methods and paths, status, timestamps, request duration, upstream time to headers or transport failure, fault type, and outcome. Process counters distinguish dispatch, injection, upstream errors, and cancellation.
- A synthetic banking API, Make targets, pinned GitHub Actions workflow, verification guide, six repository Agent Skills, and scoped local workflows for Graphify, Mainline, and RTK.

## Repository structure

| Location | Responsibility |
| --- | --- |
| `cmd/stresswire` | Configuration, logging, listener and signal handling. |
| `internal/config`, `internal/security` | Startup configuration and destination and request-target validation. |
| `internal/proxy`, `internal/telemetry` | HTTP forwarding, shutdown, event classification and counters. |
| `internal/rules`, `internal/faults` | Scenario selection and fault execution. |
| `examples/basic` | Synthetic API, YAML config, and runnable example. |
| `tests/integration`, `tests/benchmarks` | Loopback tests, asserted workload and baseline benchmarks. |
| `.github/workflows`, `Makefile` | Hosted workflow and reproducible local checks. |
| `.agents/skills`, `AGENTS.md` | Project skill instructions and activation rules. |
| `docs`, top-level Markdown | Architecture, product, roadmap, threat model, ADR, and usage. |

## Architectural decisions

The startup snapshot owns service routes and scenario assignments. One enabled scenario per service keeps precedence explicit. A fixed seed controls an independent scenario stream and reproduces decisions for a controlled sequential workload. Concurrency serialises draws while request scheduling determines which request receives each draw.

The proxy uses `net/http/httputil.ReverseProxy` and a shared direct transport. Go 1.27.5 is the verified baseline. The only external runtime dependency is `go.yaml.in/yaml/v3` v3.0.6. The module path `github.com/stresswire/stresswire` is provisional pending the public repository location. See [ADR 0001](adr/0001-explicit-proxy.md), [Go release history](https://go.dev/doc/devel/release#go1.27.5), and [YAML v3 documentation](https://pkg.go.dev/go.yaml.in/yaml/v3@v3.0.6).

## Request lifecycle

1. Validate the incoming target and resolve the longest configured route on a path segment boundary.
2. Start the service deadline, evaluate its enabled scenario, and draw once for the first matching rule if the probability is strictly between zero and one.
3. Return a synthetic response, wait for a cancellable latency fault and then forward, or forward immediately. Upstream transport errors before commitment produce 502 or 504. Stream errors after commitment abort the stream.
4. Record the outcome after handling ends. Latency can coexist in telemetry with a genuine upstream failure because forwarding follows the delay.

See the [request flow diagram](../ARCHITECTURE.md#checkpoint-a) and [configuration contract](configuration.md).

## Security considerations

The listener defaults to loopback. Outbound scheme, Host, and destination authority are fixed by trusted configuration. The proxy checks request target forms, rejects protocol upgrades and unsafe paths, ignores environment proxy settings, preserves TLS certificate verification, and relays redirects for the client to handle. Tests exercised an untrusted HTTPS rejection and successful HTTPS with synthetic trusted roots in a subprocess. Local logs omit raw paths, queries, sensitive headers, bodies, and transport error text. An upstream can still receive end-to-end authorization and cookie headers needed for the integration.

The operator controls configuration and DNS trust. Local and private upstreams are supported. The listener speaks HTTP and has no authentication. Isolate it to the intended development or test environment. See the [threat model](../SECURITY.md).

## Test and verification results

| Check | Result |
| --- | --- |
| `go mod verify` and `go mod tidy -diff` | Passed. Checksums verified and no module file changes were needed. |
| `make verify` | Exit 0. Formatting, vet, unit tests, integration tests, race detector, fuzz smoke tests, and executable build passed. |
| `make test-integration` | Passed in 1.004 s. Coverage includes HTTP and HTTPS forwarding, all fault types, cancellation during delays and streaming, deadline expiry, redirects, broken upstream streams, overload, redaction, and graceful drain. |
| `make test-race` | Passed. The integration package completed in 3.506 s with race detection enabled. |
| `make fuzz` | Both targets passed with two workers. The combined verification run executed 146,323 YAML parser cases and 505,820 request target cases. |
| `make vuln` | Exit 0. Govulncheck v1.10.0 reported no vulnerabilities at the time of the run. |
| `make workload` and `make benchmark` | Both passed. Measurements below. |
| `make run` | The executable started through this target and passed the six-request loopback smoke test. |
| GitHub Actions workflow | YAML parsed locally and the underlying checks passed. There was no hosted run in this workspace. |
| Engineering skills | Six frontmatter records matched their folder names and had activation and verification instructions. Local Graphify code-only extraction and an RTK exploratory search succeeded. Mainline v0.5.1 returned `NOT_IN_GIT_REPO` at read-only preflight. |

The sandbox could not open loopback sockets or resolve external Go services. The temporary, reviewed verification script ran in a local Terminal on the same host and produced a log with all checks exiting zero. Formatting, vet, unit tests, executable build, module checks, and independent fuzz runs also passed in the sandbox using the populated module cache.

## Benchmarks and workload

The host had an Apple M5, 24 GiB RAM, macOS 27.2.1, darwin/arm64, Go 1.27.5, `GOMAXPROCS=10`. The network benchmarks use a loopback client, the proxy, and a synthetic upstream with a small fixed response. Per-request log output is disabled for both benchmark suites and the workload. `make benchmark` ran three one-second samples. The concurrent benchmark measures amortised wall-clock time per operation.

| Benchmark | ns/op range | B/op range | allocs/op | Requests/s range |
| --- | ---: | ---: | ---: | ---: |
| Normal proxy forwarding | 61,646–63,181 | 46,541–46,588 | 156 | 15,828–16,222 |
| Concurrent proxy forwarding | 26,980–28,820 | 47,923–48,156 | 157 | 34,698–37,064 |
| Rule evaluation, match last of 16 | 45.89–46.05 | 0 | 0 | — |
| Seeded selection, one matching rule | 10.54–10.57 | 0 | 0 | — |

The workload used 16 client workers. Its mix included 2,500 eligible draws at probability 0.3 with seed 42, 2,500 genuine upstream 502 responses, and 5,000 ordinary forwarded requests. Per-request status and body assertions passed. The observed counters were 10,000 total, 9,221 forwarded, 779 injected, 2,500 upstream errors, and 0 cancelled. The run took 365 ms, measured 27,412 requests/s, and recorded p50 556 µs, p95 1.028 ms, and p99 1.256 ms. These measurements describe this synthetic loopback fixture.

## Local startup and example

Start the synthetic API in one terminal.

```sh
go run ./examples/basic
```

Start the proxy in a second terminal.

```sh
make run
```

Send requests from another terminal.

```sh
curl -i http://127.0.0.1:8080/banking/accounts
curl -i http://127.0.0.1:8080/banking/injected-outage
curl -i http://127.0.0.1:8080/banking/provider-error
curl -i http://127.0.0.1:8080/banking/injected-limit
curl -i http://127.0.0.1:8080/banking/injected-json
curl -i http://127.0.0.1:8080/banking/injected-replacement
```

The observed statuses were 200, 503, 503, 429, 200, and 202. The first 503 logged `outcome=injected` and `fault=http_error`. The genuine 503 logged `outcome=upstream_error`. The 429 included `Retry-After: 7`. Graceful stop emitted six total, two forwarded, four injected, one upstream error, and zero cancelled. See [the example guide](../examples/basic/README.md).

## Limitations and technical debt

- Configuration changes require a restart. Matching uses an exact decoded path and an optional exact method. A service can have one enabled scenario.
- Rate-limit faults are synthetic. Request replay under arbitrary concurrent ordering, recovery assertions, and persistent request history are outside Checkpoint A.
- Upstream timing ends at headers or transport failure. A service deadline after dispatch can include upload time, dialling, and transport queueing. Separate phase timings would help attribute those deadlines in later reports.
- The concurrency limit covers admitted service requests. Idle inbound sockets depend on server deadlines and host limits. Body streaming has no total transfer quota. The current synchronous local log sink can delay handlers.
- The benchmark shows zero allocations for rule evaluation and seeded selection. Loopback proxy forwarding allocates about 46–48 KiB per request in these fixtures. Profile response-copy allocation and log overhead before changing buffering.
- GitHub Actions was validated locally through YAML parsing and equivalent commands. Mainline requires a configured Git checkout for intent tracking.

## Acceptance criteria

| Criterion | Status | Evidence |
| --- | --- | --- |
| Go executable builds | Pass | `make build` via `make verify` and `make run`. |
| Proxy forwards requests correctly | Pass | HTTP preservation, base paths, fixed destination, redirects, and trusted HTTPS integration cases. |
| Five initial fault types work | Pass | Unit and network tests for all five faults. |
| YAML configuration is validated | Pass | Default, strict decoding, invalid-input and fuzz cases. |
| Rules and probabilities match the contract | Pass | Precedence, boundaries, disabled scenarios, exact matching and seed tests. |
| Context cancellation works | Pass | Delay, upstream request, streaming, and deadline integration cases. |
| Concurrent traffic passes race detection | Pass | `make test-race`, including the concurrent workload. |
| 10,000-request workload meets its assertions | Pass | Expected response bodies, statuses, and counters matched. |
| Telemetry distinguishes injected from upstream failures | Pass | Structured log assertions and example smoke output. |
| Security defaults are implemented and tested | Pass | Loopback defaults, destination checks, TLS validation, redirects, log redaction, and fuzz cases. |
| Local example works end to end | Pass | Six observed requests through `make run` and verified shutdown counters. |
| Automated tests pass | Pass | `make verify` and `make vuln` exited zero. |
| Benchmark results are recorded | Pass | Environment, three samples per benchmark, and 10,000-request measurements above. |
| CI is established and validated locally | Pass | Workflow YAML parsed and underlying commands ran locally. |
| Documentation reflects implementation and limitations | Pass | Configuration, architecture, example, verification guide, and threat model reviewed against code and checks. |

**Implemented and verified:** Checkpoint A engine, telemetry, tests, local example, tooling framework, and local CI commands.

**Implemented but not fully verified:** GitHub Actions was defined and validated locally. A hosted run remains outstanding.

**Not implemented:** Management API, SQLite, UI, SSE, external exporters, scenario execution and assertions, and release distribution.

**Blocked:** Hosted CI and Mainline repository setup require Git repository context. The workspace has no Git metadata or configured remote.

## Recommended next steps for Checkpoint B

1. Specify service and scenario management operations and the versioning rules for configuration changes.
2. Choose a SQLite driver and define transactional migrations and restart recovery tests.
3. Publish validated snapshots atomically and test concurrent edits, failed validation, and requests in flight during a reload.
4. Define the local API’s exposure and concurrency model before selecting endpoints or changing listener policy.
