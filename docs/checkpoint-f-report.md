# Checkpoint F · Engineering hardening and release readiness

Checkpoint F hardens the existing proxy, storage, CLI and embedded console, adds release verification tooling and produces local candidate archives. The principal measured change is bounded response-buffer reuse. Across five samples per build, managed workload medians moved from 44,283 to 63,538 req/s and p95 from 685 to 546 µs. The concurrent proxy benchmark allocated 48,840 → 13,623 bytes per operation. These results describe synthetic loopback fixtures.

## Checkpoint E closure and Git

Checkpoint E was already committed as `852ea35`. Its final full Go rerun and corrected management fixtures passed before that commit. The full log also recorded CLI, managed, resilience and Chrome smoke tests, frontend reproducibility, vulnerability scan and module integrity. The checkpoint was tagged locally as `checkpoint-e`; F work is on `feature/checkpoint-f`.

The fresh archived E Go suite and module integrity checks passed. Its first frontend repeat used a symlinked dependency directory and produced different Vite source paths in the manifest. Repeating with a physical dependency copy restored identical assets. The frozen archive then supplied matched benchmark, workload and profiling samples. Hosted workflows were unavailable during the local checkpoint verification.

## Security and reliability

- The proxy removes reserved capability and forwarding metadata from outbound trailers as well as headers. A synthetic transport regression verifies ordinary trailer preservation.
- SQLite startup rejects unsafe sidecars. The token reader validates the opened descriptor as well as the original path metadata. Focused security tests passed. [Structured security review](security-review.md)
- Tests cover a corrupt database without overwriting its bytes, a simulated SQLite capacity failure preserving the prior catalog, ambiguous commit handling, duplicate database ownership, and process exit before and after commit. A subprocess also leaves a persisted in-progress resilience run, which the recovery logic records as interrupted on reopening.
- The full integration suite covers graceful shutdown, streaming cancellation, socket and request deadlines, gated browser writes, event replay, subscriber bounds and cancellation. The browser smoke verified completed history after a managed process restart and session re-establishment.
- Store and stream tests exercise retained-history and event expiry. The browser smoke exercised revocation and reconnection. Browser-level timed session expiry during a running test, hardware-level power-loss behavior and real filesystem exhaustion remain outside the observed verification. A page-count fixture exercised the SQLite full-database path without writing to user data.

No external security audit was performed. Unauthorised or hostile use of the data listener, operator-controlled network placement, DNS, permissions and filesystem assumptions remain documented boundaries. [Threat model](../SECURITY.md)

## Performance and resources

The 32 KiB response buffers are owned by one forwarding operation at a time, cleared before reuse, and retained only within the smaller of 64 idle buffers and the configured handler concurrency. Concurrent, large, broken and cancelled response tests passed. Allocation profiles confirmed the prior dominant reverse-proxy copy buffer was removed from the sampled flat allocation sites. The event-ring and logging designs remain simple. Profiling did not justify queueing log messages or replacing the bounded ring.

An in-process idle managed fixture used about 1.44 MB live Go heap, six goroutines and 11 visible descriptors. One SSE connection raised those counts to 11 goroutines and 13 visible descriptors. With ongoing traffic and one subscriber, the F fixture recorded 5.29 MB live heap, 133 goroutines, 77 visible descriptors and 115,368 bytes of SQLite files. Shutdown after traffic drained took 51.89 ms. The standalone F checkout sample reached proxy readiness in 2.778 ms, used 23.3 MB peak RSS and finished in 162 ms. [Measurement methodology, ranges and limits](performance-report.md)

## Browser, platform and accessibility

The embedded console kept its approved visual design. The app sends only the local origin as referrer on same-origin management requests, preserving exact Origin validation across the tested browser engines. Keyboard focus returns to confirmation controls when the dialog is dismissed. The traffic chart has a textual time distribution and a higher-contrast outline.

The browser suite tested Chrome and Playwright Chromium, Firefox and WebKit workflows. Chrome, Chromium and WebKit completed their checks. Firefox also passed the full smoke after the harness removed macOS-created deny-delete ACLs from its disposable profile and treated the browser’s blocked default favicon request as expected. The WebKit harness accounts for the single inline style its screenshot helper attempts to insert per capture. The application CSP stays enforced. Actual Safari, assistive-technology testing and hosted operating-system runners remain separate verification gates. [Platform and browser statuses](platform-compatibility.md), [accessibility evidence](accessibility-review.md)

All five CGO-free targets built. macOS arm64 exercised the full runtime, and the packaged Intel Mac executable ran `version`, offline validation and the passing banking suite under Rosetta. It cleaned up the test scope and produced JSON and JUnit reports. ARM and Intel Linux and Windows have explicit compile-only local status. The Dockerfile and smoke script are prepared. Both regular Terminal attempts found the Docker daemon unavailable. [Distribution](distribution.md)

## Archives, onboarding and integrity

The five candidate archives in local `dist/checkpoint-f/` passed their SHA-256 checks. Each includes the executable, project licence, embedded-browser notices, linked module notices and an SPDX SBOM. The darwin-arm64 binary and archive reproduced byte for byte in a second build, and the executable extracted from the archive passed offline config validation. Cycle outputs are identified as dirty-tree local candidates. Public version and licence confirmation apply before publication. [Attribution and release gates](release-readiness.md)

Fresh temporary-state onboarding passed source install, `init`, offline validation, passing and deliberately failing suites, JSON and JUnit parsing and listener cleanup. The measured run took 1.281 s using an installed toolchain and warm module/build caches. It included 0.300 s for source installation, 0.245 s for fixture compilation and 0.268 s from fixture process start to readiness. The public tutorial uses three commands once the checkout exists. The measurements exclude cloning, dependencies and browser setup. [Onboarding tutorial](first-resilience-test.md)

`make verify` passed after the SQLite test correction and WebKit compatibility change. The later chart outline change passed reproducible frontend verification and the final Firefox smoke. The underlying smoke suites, `go mod verify`, `go mod tidy -diff`, govulncheck and npm audits passed. The added subprocess crash regressions passed separately with the race detector. Workflow YAML parsed locally, and the equivalent main checks and release commands ran locally. Hosted results remain outstanding.

## Acceptance and Checkpoint G

| Criterion | Evidence |
| --- | --- |
| E verification and recoverable baseline | Verified final E checks, exact commit and local tag. |
| Security and regression coverage | Reviewed the proxy, management, storage, CLI, browser and dependency boundaries. Confirmed findings fixed and tested within the scope of the [security review](security-review.md). Native ACL and deployment assumptions are explicit. |
| Performance and resource limits | Measured repeated matched workloads, profiled buffer allocation and event ring, evaluated logging sinks, and verified buffer isolation and live-stream limits. Browser-process and long-duration measurements are outstanding. |
| Reliability and shutdown | Existing network and new process-exit, corruption and SQLite capacity regressions passed. Physical power loss and OS-level disk-full testing are outside the verified set. |
| Platform and browser | All five builds and local macOS arm64 runtime verified. Chrome, Chromium, Firefox and WebKit passed their respective local browser runs. The packaged Intel Mac banking suite passed under Rosetta. Native target runtimes, Safari and assistive-technology coverage remain explicit gaps. |
| Packaging and installation | Archives, checksums, SPDX/notice files, reproducibility sample and extracted executable validation passed. Docker runtime is blocked by the unavailable daemon. |
| Developer onboarding | Source install, disposable state, pass/fail examples, reports and cleanup verified. The CLI and propagation recipes passed. |
| Hosted CI and publication | Hosted CI, licence confirmation and a release decision are outstanding. No public artifacts were published. |

Before an unrestricted release, verify the hosted workflows, native target environments and Docker operation. Complete the assistive-technology and browser checks, confirm the licence and release version, then regenerate and verify the exact archives from a reviewed committed revision.
