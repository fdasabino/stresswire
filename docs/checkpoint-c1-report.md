# Checkpoint C1 completion report

## Executive summary

Checkpoint C1 prepares the verified Stresswire control plane for a same-origin frontend. Managed mode serves an embedded engineering harness, establishes short-lived browser sessions through an operator-issued bootstrap code, and streams redacted traffic and configuration events from the existing retention ring. The production React interface, Figma design and design system remain Checkpoint C2 work.

## Git baseline

Checkpoint B is preserved at commit `fc8f9a8`, tagged locally as `checkpoint-b`. The branch `feature/checkpoint-c` starts at that exact commit. The original `checkpoint-a` tag and the Checkpoint B verification report remain available. The unrelated `cd` file was preserved. The workspace has no configured remote. [Checkpoint B report](checkpoint-b-report.md)

## Browser integration architecture

The numeric loopback management listener serves `/app/` and keeps `/api/v1/` reserved for management operations. C1 embeds a small HTML shell and one external JavaScript module in the Go binary. Application navigation uses the shell and missing assets return 404. Responses use no-store caching, and the shell uses a restrictive CSP, same-origin resource policy and no-referrer headers. The harness requires no Node dependencies at build time. C2 can put Vite output behind the same paths and cache manifest-backed content-hashed assets. The planned watch/rebuild workflow retains the same-origin policy during development. [Architecture decision](adr/0004-browser-sessions-and-streaming.md), [browser walkthrough](browser-integration.md)

## Authentication lifecycle and security

The existing private-file CLI bearer remains available. The operator can issue one pending random 256-bit bootstrap code at a time. It expires after two minutes and redemption is atomic. The browser receives a separate 256-bit credential valid for 30 minutes. It keeps the credential in tab memory and supplies it explicitly in Authorization headers. The server stores hashes in process memory and allows eight active sessions. A browser can revoke its own session. The operator can revoke all sessions and the pending code. Restart invalidates all browser credentials.

Numeric loopback binding, actual peer and exact Host checks are common to the asset and API routes. CLI bearer calls continue to reject Origin and Fetch Metadata headers. Browser API calls require same-origin Fetch Metadata and a custom marker. Browser mutations also require the exact Origin. Browser credentials are neither ambient cookies nor persistent storage. The design trusts local browser extensions and code run on the management origin. Loopback HTTP provides no TLS guarantees. See [the security model](../SECURITY.md#management-listener).

## SSE and event semantics

The live route uses the existing 1,024-entry ring and has four independent subscriber slots. One handler per stream copies pages of up to 100 entries and writes frames outside the ring lock. A 100 ms poll interval avoids notification work on the proxy path. Heartbeats, two-second write limits, credential expiry, disconnect cancellation and shutdown bound reader lifecycles. The server reports process reset and retention gaps as distinct events. `Last-Event-ID` and initial query cursors use a process identifier paired with the sequence. A browser fetch stream can send the browser session Authorization header. Counters stay process-local and independent of retention. [Streaming protocol](event-stream.md), [event model](event-model.md)

## API contract and design handoff

The original 22 operations remain available. C1 adds operator bootstrap, browser credential exchange and revocation, and SSE. Status now includes a process ID and monotonic uptime in seconds. Resource IDs, catalog validation and ETag concurrency semantics are unchanged. The OpenAPI 3.1 contract remains authoritative for JSON shapes, and the streaming extension defines each frame payload. TypeScript generation was evaluated for C2. C1 introduces no generator or hand-written TypeScript model. [OpenAPI](openapi.json), [API reference](management-api.md)

| Handoff file | Design input |
| --- | --- |
| [Product workflows](design-handoff/product-workflows.md) | Connection, dependency setup, failure exercises, config transfer and observation. |
| [Screen inventory](design-handoff/screen-inventory.md) | All proposed screens, backed actions and unsupported capabilities. |
| [Data dictionary](design-handoff/data-dictionary.md) | Counter definitions, event fields, process identity and locally derived rates. |
| [Interaction states](design-handoff/interaction-states.md) | Loading, empty, expired, disabled, stale revision, disconnected and event-gap transitions. |
| [Frontend API contract](design-handoff/frontend-api-contract.md) | Operation mapping, credentials, pagination and resource constraints. |
| [Synthetic fixtures](design-handoff/synthetic-fixtures.json) | Standalone JSON, YAML and SSE payloads checked against the management schemas. |

## Test results

| Check | Result |
| --- | --- |
| Checkpoint B verification | Existing archived baseline and prior verification logs reviewed. The tagged commit is unchanged. |
| Formatting, vet, module integrity and builds | `make lint build`, `go mod verify`, `go mod tidy -diff`, and `CGO_ENABLED=0 make build` passed. The harness JavaScript also passed `node --check`. |
| Full suite | `make verify` exited 0. Unit, integration, and race tests passed, including concurrent proxy completions and configuration edits while streaming, and shutdown of an active stream while an in-flight proxy request finished. |
| In-process HTTP streaming | A real Go HTTP stream over `net.Pipe` passed under the race detector. It sent events beyond the short server write timeout and ended cleanly on shutdown. |
| Fuzz smoke | Five targets passed. The Terminal run executed 5,893 YAML cases, 544,230 request targets, 62,697 management JSON inputs, 105,320 browser credential inputs and 138,735 event cursor inputs. |
| Contract and fixtures | Original 22 management operations, new browser contracts, SSE frames and 26 handoff samples passed shape or response validation. |
| Asserted workloads | Six 10,000-request samples passed: three file-mode runs and three managed runs. Each managed run included ten successful concurrent configuration writes. |
| CGO-free managed smoke | Exit 0. Verified normal authorization, injection and genuine upstream attribution, clean restart at revision 4 and crash recovery at active revision 5. |
| Headless Chrome | `make smoke-browser` exited 0 with Chrome 159.0.8154.59 and Node 26.7.0. The embedded module exchanged an operator code, retrieved services, received live SSE, activated a scenario, observed the injected 503, and ended the browser session. The operator probes use Node's plain HTTP client so Fetch Metadata remains exclusive to the browser. |
| Vulnerability scan | Exit 0. Pinned govulncheck v1.10.0 reported no vulnerabilities. |

## Benchmark comparison

The proxy benchmark used macOS 27.2.1, Apple M5, darwin/arm64, Go 1.27.5, `GOMAXPROCS=10`, and synthetic TCP loopback traffic. All numbers are medians of three one-second samples. The subscriber fixtures used authenticated network connections. Request logging was disabled.

| Concurrent forwarding fixture | µs/op | Requests/s | Bytes/op | Allocations/op | Event frames/s |
| --- | ---: | ---: | ---: | ---: | ---: |
| B · counters only | 28.061 | 35,637 | 47,949 | 157 | — |
| B · retention | 32.705 | 30,576 | 48,914 | 157 | — |
| C1 · counters only | 29.758 | 33,605 | 48,006 | 157 | — |
| C1 · retention with no subscribers | 32.995 | 30,307 | 48,973 | 157 | — |
| C1 · one SSE subscriber | 28.792 | 34,732 | 47,797 | 157 | 956.9 |
| C1 · four SSE subscribers | 30.266 | 33,040 | 47,812 | 158 | 3,806 |

C1 retained forwarding without readers was 0.9% below the Checkpoint B median. The ranges with zero, one and four subscribers overlapped. For example, throughput ranged from 29,523 to 35,890 req/s with one subscriber. The higher subscriber medians do not establish that adding readers speeds forwarding. Event-frame throughput reflects bounded replay and is an aggregate across subscribers.

| 10,000-request workload | B median req/s | C1 median req/s | B p95 | C1 p95 |
| --- | ---: | ---: | ---: | ---: |
| File mode | 29,785 | 29,751 | 891 µs | 886 µs |
| Managed mode with concurrent commits | 35,591 | 35,262 | 732 µs | 744 µs |

Each sample asserted 9,221 forwards, 779 injected responses, 2,500 genuine upstream errors and zero cancellations. All ten unrelated managed changes overlapped traffic in each managed sample. Each managed run observed 10,010 ring insertions and accounted for 8,986 overwrites.

The current branch was benchmarked in-process on the same machine. The synthetic proxy route injected an HTTP 503 without upstream dispatch. Live SSE readers used real Go HTTP framing over in-memory pipes. Samples are medians of three one-second runs, with request logging disabled.

| Subscribers | Time/op | Bytes/op | Allocations/op |
| --- | ---: | ---: | ---: |
| 0 | 822.1 ns | 1,688 | 20 |
| 1 | 881.1 ns | 1,689 | 20 |
| 4 | 928.5 ns | 1,693 | 20 |

The one- and four-reader medians were 7.2% and 12.9% higher in this fixture. Timing ranges overlapped. This fixture isolates the synthetic response and event handling path. It does not measure TCP forwarding or establish a network regression against Checkpoint B.

The full-ring writer alone recorded 48.81 ns/op and zero allocations in the Terminal run compared with 49.01 ns/op and zero allocations in Checkpoint B. The publisher path and response copy buffer remain unchanged. Review [the verification guide](verification.md) for reproduction.

## Limitations and outstanding engineering work

- The production graphical interface and build pipeline follow a separate design review. The harness is dependency-free and limited to exercising connection, service reads, activation, stream reception and logout.
- Browser session state is deliberately tab-local. A reload requires a new bootstrap code. Browser authentication requires a browser that sends Fetch Metadata on numeric loopback HTTP and a non-default management port. No account or OAuth system is introduced.
- The ring supplies bounded, process-local observations. It has no persistent traffic or time-series history. Stream replay can overrun when traffic outpaces the reader, and the protocol reports the missing range. A failed session cannot reconnect until the operator supplies a fresh code.
- Four live streams keep their own bounded polling and write budgets. Changing that capacity or the poll interval needs measurement against C2's actual workload.
- Hosted GitHub Actions remains outstanding in this checkout because no remote is configured. The CGO-free managed smoke was verified locally. Actual browser execution was verified in Chrome on macOS. Other browser and operating-system combinations remain untested.

## Acceptance evidence

| Criterion | Status | Evidence |
| --- | --- | --- |
| Checkpoint B recoverable | Verified | Local tag `checkpoint-b` points to `fc8f9a8`. `feature/checkpoint-c` starts there. |
| Existing engine and API continue to work | Verified | Package and 22-operation contract checks, loopback suite and managed smoke passed. |
| Secure browser architecture implemented | Verified in Go | Same-origin asset delivery, CSP, bootstrap and browser-session handlers exercised through package tests. |
| Real browser integration | Verified | The headless Chrome smoke passed against the CGO-free-capable executable, including browser redemption, scenario activation, live traffic and logout. |
| Browser authentication and origin policy | Verified | Bootstrap single-use, expiry, revocation, capacity, CLI bearer interoperability and strict origin checks passed under race detection. |
| Bounded replay and reconnection | Verified in-process | Resume header precedence, cursor validation, bounded replay and normal HTTP stream framing tests passed. |
| Slow clients and retention bounds | Verified | A stalled writer timed out while the publisher filled and overwrote the ring. Reader slot cleanup and hard capacity tested. |
| Restart and gap detection | Verified | Confirmed distinct process resets, future cursor resets and retention-gap notifications. |
| Existing API semantics, frontend contract and handoff | Verified | Legacy operation tests, additive OpenAPI checks and all six handoff files. |
| Synthetic fixtures | Verified | Tested JSON, YAML and SSE payloads against the documented schemas and cursor parser. |
| Existing and new verification suites | Verified | Formatting, vet, build, unit and integration, race and fuzz passed. |
| Vulnerability scanning | Verified | `make vuln` exited 0 with no reported vulnerabilities. |
| Performance effects | Verified | Measured real forwarding and synthetic-path costs with zero, one and four subscribers. |
| Known limitations documented | Verified | Browser threat model, stream bounds, remaining verification and unsupported metrics documented. |
| Production React interface, Figma design and persistent time-series | Outside C1 | Reserved for later scope. |
