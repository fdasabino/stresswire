# Checkpoint E · CLI and CI/CD

Stresswire now runs resilience suites from a single Go executable. The CLI starts an isolated proxy for a local project or submits an existing suite to an explicitly selected managed instance. JSON retains the Checkpoint D report contract. JUnit gives CI a parsed representation of assertions, execution and cleanup. The browser remains available through the existing embedded console.

## Baseline and delivery

The reviewed Checkpoint D2 commit is `68ba872`, tagged `checkpoint-d2`. The working branch is `feature/checkpoint-e`. The baseline passed Go formatting, vet, unit and integration tests, race detection, six fuzz targets, the reproducible frontend build, the managed, resilience and Chrome smoke tests, govulncheck, the 10,000-request workloads and benchmarks. There is no configured Git remote. Hosted CI remains outstanding. [Checkpoint D2 report](checkpoint-d2-report.md)

## Commands and architecture

| Command | Function |
| --- | --- |
| `init` | Creates three non-overwriting synthetic project files. |
| `start` | Starts the existing executable in file or managed mode. Legacy leading flags remain valid. |
| `status` | Reads the authenticated status of one selected numeric loopback instance. |
| `ui` | Opens the credential-free loopback URL and issues a short-lived code for manual entry. |
| `validate` | Validates proxy settings, application allowlists and portable definitions offline, including cross-references when all are supplied. |
| `test` | Executes a suite or case in isolated standalone state or against an existing managed catalog. |
| `report` | Exports a retained terminal report as JSON or JUnit. |
| `version` | Prints available module, toolchain, platform and VCS metadata. |

The standard library’s `flag` package handles the flat command surface. Cobra was considered for a larger nested interface. No Go or Node dependencies were introduced. Standalone mode composes the existing control plane, proxy and runner with a private temporary SQLite database. It binds the configured loopback proxy, checks readiness, records the run, drains and removes temporary state before exit. Managed mode uses bearer-authenticated HTTP with revision-checked admission and the same durable runner. Interruption attempts bounded cancellation and cleanup. [ADR 0007](adr/0007-command-line-and-headless-tests.md), [CLI reference](cli.md)

### Exit codes and reports

`0` means successful execution and cleanup. `1` means assertion failure, `2` invalid input, `3` inconclusive evidence, `4` infrastructure or output error, `5` unconfirmed cleanup, `124` timeout, and `130` cancellation. The report command separately indicates whether export succeeded.

JUnit treats required inconclusive evidence, execution errors, cancellation, timeout and cleanup failure as errors. Failed assertions are failures. Cases retain contextual identifiers and the suite records definition and catalog revisions, final state and cleanup. Recovery assertions appear as dedicated assertion cases. JSON remains the authoritative source for detailed, redacted observations and historical definitions. [Report contract](reports.md)

## Examples, recipes and CI

| Fixture | Verified application-level result |
| --- | --- |
| [Banking](../examples/resilience/README.md) | The fallback-and-recovery case passed. The deliberately incorrect status assertion failed with the fault and recovery recorded as passing. |
| [E-commerce checkout](../examples/ecommerce/README.md) | Synthetic HTTP 503 at the provider resulted in the expected controlled checkout failure and restored checkout. |
| [Fintech account balance](../examples/fintech/README.md) | A malformed provider reply caused the expected fallback and the live balance returned after restoration. |
| [AI provider fallback](../examples/ai-fallback/README.md) | A synthetic HTTP 429 produced the expected fallback and normal responses resumed. |

The smoke test parsed both formats for the five executions. The Go, Node.js/TypeScript and Python recipes passed a concurrent-request probe with distinct, absent and duplicate synthetic context values, including an untagged follow-up. The [GitHub Actions example](../.github/workflows/resilience-example.yml) builds from the workflow commit SHA, checks readiness, preserves JSON and JUnit on failure and gates later jobs on the CLI result. Its YAML parsed locally and its underlying checkout fixture command passed. [Propagation recipes](integration-recipes.md), [CI guide](ci-resilience.md)

## Verification

| Check | Result |
| --- | --- |
| CLI and recipe smoke | `CGO_ENABLED=0 make smoke-cli` passed. The Go, TypeScript and Python fixtures used local synthetic services. |
| Reproducible browser assets | `make web-verify` passed all six tests, TypeScript checking, generated types and the embedded bundle comparison. |
| Compatibility | CGO-free managed, resilience and Chrome smoke tests passed. Chrome 159.0.8154.59 exercised the existing proxy and resilience console flows. |
| Security scan | `make vuln` reported no findings and `go mod verify` passed. |
| CLI Go tests and full Go verification | The first run exposed two management test fixture defects, an invalid sample process ID and a database directory without private permissions. After both were corrected, the focused CLI suite and `make verify` passed, including unit and integration tests, race detection, six fuzz targets, and the build. |
| Source install | `go install -trimpath ./cmd/stresswire` installed the executable to a temporary GOBIN. Its version command reported the toolchain and actual dirty VCS metadata. |
| Cross-builds | CGO-free builds for Linux amd64 and Windows amd64 completed locally. |
| Hosted workflow | Outstanding. No authorised remote is configured. |

## Performance and onboarding

The comparison used an Apple M5, Darwin arm64, Go 1.27.5, GOMAXPROCS 10 and 16 workload workers. Each reported workload exercised 10,000 requests. All four runs recorded 9,221 forwards, 779 injected responses, 2,500 genuine upstream errors and zero cancellations.

| Workload | D2 throughput | E throughput | D2 p95 | E p95 |
| --- | ---: | ---: | ---: | ---: |
| File mode | 33,701 req/s | 36,909 req/s | 786 µs | 724 µs |
| Managed mode with concurrent edits | 39,269 req/s | 43,808 req/s | 777 µs | 691 µs |

| Benchmark, median of three 300 ms samples | D2 ns/op | E ns/op | D2 / E bytes per op | D2 / E allocations per op |
| --- | ---: | ---: | ---: | ---: |
| Proxy forwarding | 71,644 | 63,081 | 46,814 / 46,764 | 157 / 157 |
| Concurrent proxy | 35,414 | 31,319 | 49,003 / 48,889 | 158 / 157 |
| Concurrent proxy with one stream subscriber | 26,517 | 25,685 | 47,049 / 47,038 | 156 / 156 |

These are fixture-specific measurements. The changes do not alter normal proxy forwarding. The elapsed differences across the small sample describe run-to-run variation.

The tutorial requires three commands from an existing checkout, including the build, fixture start and test. The two-command automated run built the executable, started the banking fixture, and completed its passing case in 1.67 s with a warm Go build cache and fresh temporary state. This excludes cloning and dependency downloads.

CLI configuration load through proxy readiness took 2.577–9.448 ms across five smoke executions. In a separate checkout-fixture sample, the standalone command reached proxy readiness in 7.740 ms, completed in 306 ms, and peaked at 23.4 MB resident memory. Peak memory covers the Stresswire process. The fixture ran separately. [Tutorial](first-resilience-test.md)

## Security and known limits

The management client reads a private token file, uses a fixed numeric loopback authority and rejects redirects. Browser launch argument lists contain the console URL only. Standalone mode creates no management listener or token. It uses startup-allowlisted applications and an isolated database. Output files are create-only and private. Imported YAML remains data and can select only implemented steps and assertions. A hard kill or host failure may leave a standalone state directory or prevent report export. A lost managed admission acknowledgement requires checking history before retrying. [Threat model](../SECURITY.md)

Independent Windows and Linux execution and OS browser launching were outside the local Darwin verification. Java and .NET recipes, release distribution, packaging and public deployment remain deferred.

## Acceptance and Checkpoint F

| Criterion | Evidence |
| --- | --- |
| Coherent workflow and documentation | The repository includes the CLI reference, onboarding tutorial, report guide and CI guide. |
| Headless and managed execution, isolated state and stable exit codes | CLI tests verified standalone outcomes, signal cancellation, timeout, invalid startup and listener cleanup. Managed execution verified retained reports, deadline-driven cancellation and unchanged live proxy behavior. |
| Inconclusive evidence, JSON and JUnit | Exit and XML mapping tests passed. The fixture suites produced reports verified by JSON and XML parsers. |
| Recipe safety and synthetic business scenarios | All four projects and all three concurrent propagation probes passed. |
| Compatibility, full verification and CI example | The final Go suite and compatibility smokes passed. The CI example’s checkout fixture ran locally. Hosted CI remains outstanding. |
| Security and onboarding | Threat model and guides updated. The vulnerability scan reported no findings. |

Checkpoint F can use the measured baseline to evaluate workload variance, installation and startup across target platforms, and the planned standalone executable and Docker packaging.
