# Checkpoint C2 · Embedded Stresswire console

The approved Figma design now runs in the Go executable at `/app/` in managed mode. The console uses the existing versioned management API, SQLite-backed catalog, same-origin browser sessions and bounded event stream. A standard Go build starts and serves the console without a Node process or network access for browser assets. [Approved design](https://www.figma.com/design/OWPOpAhiDuIf6KR0ds1oRt?node-id=3-53), [browser walkthrough](browser-integration.md), [asset delivery ADR](adr/0005-embedded-console.md)

## Delivered

| Area | Capability |
| --- | --- |
| Overview | Five process counters, the active scenario summary and a 60-second chart of retained request completions. A partial window is marked when retention or connectivity can affect its counts. |
| Services | Catalog, destination details, create, edit and delete. The detail page shows scenarios that prevent deletion and links to the service’s live traffic. |
| Scenarios | Create and edit ordered rules for all five fault types. Activate, deactivate and delete a saved scenario. A conflict names the already active scenario. Editors retain drafts after a stale revision and show the latest saved resource on request. |
| Live traffic | Read a bounded set of request completions and configuration changes, filter locally, inspect a selected request or open its detail view. Fault selection and genuine upstream failure remain separate indicators. |
| Configuration | Browse retained revision summaries, validate and confirm revision-checked YAML replacement, and download the catalog and effective startup configuration. |
| Settings and access | Inspect effective settings, version, uptime, revision and expiry. Redeem an operator-issued code and end the browser session. Keep the existing CLI bearer workflow. |

Writes use the reviewed ETag. The tab keeps its session and recent events in memory. Streams reconnect with their last processed cursor, report overwritten sequence ranges, and distinguish resets. The browser uses the existing management origin and credentials. Its shell is uncached and Vite’s hashed JavaScript, CSS and fonts use immutable cache headers. The executable also serves the bundled licenses at `/app/licenses.md`.

The UI source is under `web/`, with generated TypeScript definitions from the [OpenAPI document](openapi.json). The Vite output in `internal/management/ui/` contains 488,648 bytes across 12 static assets, plus the small HTML, manifest and notices. JavaScript is 273,780 bytes and CSS is 18,052 bytes before compression. The client bundles local IBM Plex fonts and makes no CDN requests.

## Verification

Go verification ran on macOS 27.2.1 / arm64, Apple M5, Go 1.27.5. The browser smoke tests used headless Chrome 159.0.8154.59 with Node 26.7.0 at compact and 1,440-pixel desktop widths. The final reproducibility check and a clean, offline lockfile install also ran with Node 26.15.0.

| Check | Result |
| --- | --- |
| `make web-build web-verify` | Passed on the final frontend. Type checking, three stream parser and retention tests, and exact comparisons of regenerated OpenAPI types and Vite output passed. |
| `make verify` | Passed Go formatting, vet, unit and integration tests, race detector, build and all five fuzz smoke targets. |
| Go module integrity | `go mod verify` passed. `go mod tidy -diff` returned no diff. |
| `CGO_ENABLED=0 make smoke-managed` | Passed the managed example with authorization, request attribution, and graceful and forced restart recovery. |
| `make smoke-browser` | Passed real browser sign-in, service and scenario CRUD, stale-revision review, activation conflicts, activation and deactivation, streamed request inspection, YAML validation and import, redaction, and logout. The final desktop run rebuilt the frontend before testing. The test checked embedded styles, a local font, and empty web storage. |
| Asset delivery | Targeted management tests passed under the race detector. They verify HTML, manifest-backed assets, licensing, conditional and immutable caching, browser security headers, Host checks and separation from the authenticated API. |
| Vulnerability scans | govulncheck v1.10.0 and npm audit each exited 0 with no reported vulnerabilities. |
| Hosted CI | Workflow pins the Node setup action and adds locked frontend install, verification and audit. The workflow parsed locally. Hosted execution is outstanding. The working repository has no remote. |

## Comparable proxy workloads

One 10,000-request run per mode on the same host class as C1. The managed fixture committed ten concurrent configuration changes, recorded 10,010 events and accounted for 8,986 overwrites. Each run asserted 9,221 forwards, 779 injected responses, 2,500 genuine upstream errors and zero cancellations.

| Workload | C1 median req/s | C2 req/s | C1 p95 | C2 p95 |
| --- | ---: | ---: | ---: | ---: |
| File mode | 29,751 | 30,398 | 886 µs | 956 µs |
| Managed mode with concurrent commits | 35,262 | 38,334 | 744 µs | 776 µs |

| Concurrent TCP forwarding | C1 median req/s | C2 req/s | C2 bytes/op | C2 allocations/op |
| --- | ---: | ---: | ---: | ---: |
| Retention, no stream subscribers | 30,307 | 33,508 | 47,811 | 156 |
| One SSE subscriber | 34,732 | 34,385 | 47,640 | 157 |
| Four SSE subscribers | 33,040 | 30,196 | 47,691 | 158 |

C2 forwarding figures are from one one-second sample per benchmark with log output disabled. C1 figures are medians of three one-second samples. The C2 changes affect static delivery and the browser. The proxy forwarding and streaming implementation are unchanged. The observed variations across the single samples do not establish a performance trend. The full-ring recorder measured 51.82 ns/op with zero allocations. [C1 baseline](checkpoint-c1-report.md#benchmark-comparison)

## Verification limits and follow-up

- Browser checks ran in Chrome on macOS with synthetic local data. Other browser engines and operating systems have no end-to-end coverage in this checkout.
- The retention window remains process-local and bounded to 1,024 events, with a four-stream server limit. Reloading or restarting requires a fresh bootstrap code. Persistent time-series, recovery assertions, and production deployment are outside C2.
- The primary data contract remains [OpenAPI](openapi.json). Browser compatibility and accessibility review beyond the tested flows can continue against the embedded console.
- C2 work is local on `feature/checkpoint-c`, based on C1 commit `dc9e761`. The Checkpoint A and B tags remain recoverable.
