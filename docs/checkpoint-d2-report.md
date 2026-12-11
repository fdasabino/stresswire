# Checkpoint D2 · Resilience testing console

The embedded console adds suite and test editing, portable YAML transfer, isolated test execution, persisted progress, run history, assertion evidence and JSON report downloads. It uses the Checkpoint D runner and OpenAPI 1.2.0 without changing Go code, the API schema, persistence or proxy behavior.

## Baseline and delivery

The reviewed Checkpoint D baseline is preserved at `96a5493` under the local `checkpoint-d` tag. The implementation is on `feature/checkpoint-d2`. This checkout has no Git remote. Hosted CI verification remains outstanding. [Checkpoint D completion report](checkpoint-d-report.md)

## Design and workflows

The operator approved the separate D2 visual review before implementation. The review page has 13 editable desktop and compact frames. The console retains the existing shell, IBM Plex fonts, colors, buttons, forms, tables and status treatments. Resilience appears once in the main navigation. Its suite and history views link to case and run details. Wide tables use labelled records at compact widths. [Approved D2 review](https://www.figma.com/design/OWPOpAhiDuIf6KR0ds1oRt?node-id=12-98), [screen and interaction handoff](design-handoff/resilience-testing.md)

| Screen | Implemented behavior |
| --- | --- |
| Overview | Displays the latest persisted run and its state alongside the existing proxy monitoring. |
| Suites and cases | Shows saved case counts and revisions. Creates and deletes suites, reorders cases, and adds, edits or deletes individual cases. A stale revision preserves the draft and requires explicit review before retrying. |
| Test editor | Separates the startup-allowlisted application from the dependency scenario. Edits the baseline, activation, application requests, restoration, optional recovery wait and verification. Supports all 13 Checkpoint D assertion types and links to the bundled local integration instructions. |
| YAML transfer | Previews a file or pasted YAML. Validates against the backend, imports a new suite, requires review before replacing a saved revision, and downloads the saved YAML. |
| Running and completed execution | Starts a saved case or suite, handles the single-run limit and requests cancellation. Shows saved steps, completed assertions and elapsed time. The next unrecorded step is identified from the plan. |
| Run evidence | Shows the recorded definition, application response observations, capability-attributed proxy evidence, assertion outcomes, recovery and cleanup. Keeps failed assertions, execution errors and inconclusive evidence distinct. |
| History and reports | Pages through the latest 64 retained runs. Shows captured definitions and revisions, including after subsequent suite edits or deletion. Downloads terminal JSON reports from the authenticated endpoint. |

### Browser screenshots

| Desktop at 1,440 px | Compact at 390 px |
| --- | --- |
| [Test editor](design-handoff/d2-browser/desktop-test-editor.png) | [Test editor](design-handoff/d2-browser/compact-test-editor.png) |
| [Persisted run progress](design-handoff/d2-browser/desktop-running.png) | [Inconclusive run with attribution gaps](design-handoff/d2-browser/compact-inconclusive-run.png) |
| [Failed application assertion with successful fault injection and recovery](design-handoff/d2-browser/desktop-failed-run.png) | |

## API integration and security

The browser uses the generated OpenAPI types and existing same-origin client. The application target lookup returns allowlisted IDs. Suite mutations, definition replacement and run admission use the reviewed suite ETag. Durable run details are retrieved from the run API. Lifecycle frames refresh relevant reads, and active detail views poll while a stream is disconnected. Existing API consumers use the same routes and schemas as before. [Operation inventory](design-handoff/resilience-testing.md#api-integration)

The console retains the in-memory browser session credential, origin and peer validation, the required browser request header and authenticated event delivery. It renders text with React escaping and checks the content type before offering JSON or YAML downloads. It never needs a runner capability value. Evidence views show persisted status, count and timing fields alongside safe authored expectations. Arbitrary observed header or JSON values, raw traffic bodies and queries are outside these screens. [Threat model](../SECURITY.md), [capability propagation reference](resilience-testing.md)

## Verification

| Check | Result |
| --- | --- |
| Baseline | `make web-verify`, formatting, vet, build and targeted race tests passed before implementation. |
| Frontend | `make web-verify` passed. Six tests, TypeScript verification, regenerated OpenAPI types and embedded asset comparison passed. |
| Go build and modules | `make lint build` and `go mod verify` passed on Go 1.27.5 for Darwin arm64. Go emitted a stat-cache write warning in the read-only module cache. |
| Targeted security and contract race tests | Management and storage selections passed, including OpenAPI contract, browser session, embedded delivery and migration coverage. |
| Full Go verification | `make verify` passed in the operator’s terminal. Formatting, vet, unit and integration tests, the full race suite, all six fuzz targets and the application build passed. |
| CGO-free smoke tests | `CGO_ENABLED=0 make smoke-resilience smoke-managed` passed. The fallback-and-recovery test passed. The deliberately incorrect application assertion failed while its fault and recovery assertions passed. The managed fixture verified graceful restart and recovery after forced termination. |
| Vulnerability scan | `make vuln` completed with govulncheck v1.10.0 and reported no vulnerabilities. |
| Browser verification | `make smoke-browser` passed on Chrome 159.0.8154.59 after the test was corrected to wait for the saved case table after import. It exercised the existing console, case and suite CRUD, revision conflicts, YAML transfer, passing, failing, inconclusive and cancelled execution, persisted history, exact JSON download, stream reconnection, session revocation and sign-in, and live scenario isolation. The console was served by the compiled Go executable using its embedded assets. |
| Visual and accessibility review | Inspected the running console at 1,440 px and 390 px. The compact editor and evidence view fit without horizontal overflow. The browser smoke verified visible focus after Tab and Escape dismissal of the integration dialog. Sampled existing text and badge contrast against the canvas exceeded 4.5:1. [Design review snapshots](design-handoff/resilience-testing.md#review-material) |

### Embedded assets

The bundle includes the local integration and assertion guides. Runtime dependencies and locally served font assets are unchanged. Sizes are bytes from the checked-in assets using `gzip -n` for the compressed comparison.

| Asset | D raw | D2 raw | D gzip | D2 gzip |
| --- | ---: | ---: | ---: | ---: |
| JavaScript | 273,881 | 340,826 | 83,266 | 102,513 |
| CSS | 18,052 | 21,096 | 4,961 | 5,526 |

## Limits

The console shows the next unrecorded step based on persisted progress. Missing capability propagation can leave proxy assertions inconclusive. The retained history is limited to 64 runs. The suite identifier is immutable. Application targets remain startup configuration. JUnit, parallel execution, aggregate resilience metrics and CI/CD integration are outside D2.

The Go suite covers process interruption, stream restart detection and retention gaps. The D2 Chrome smoke covers stream disconnection and cursor-based reconnection. Browser-level verification of a process restart during an active run, retention expiry and an assistive-technology walkthrough remains outstanding.

## Acceptance

| Criterion | Status |
| --- | --- |
| Recoverable Checkpoint D baseline | Verified local tag and branch. |
| Approved layout, suite and test authoring, run details, real outcomes and report access | Verified in Chrome. The passing and deliberately failing fixtures also passed their smoke expectations through the direct API. |
| Progress and recovery | Verified persisted progress, cancellation, recovery assertions and cursor reconnection in Chrome. Go tests cover process interruption and event gaps. |
| Capability guidance and existing security boundaries | Verified browser guidance, inconclusive evidence, session invalidation, unchanged live scenario activation, and the existing contract and session tests. |
| Reproducible embedded build | Verified by `make web-verify` and the Go build. |
| Existing browser workflows, desktop and compact screenshots, keyboard and accessibility | Browser smoke, five screenshots, focus visibility, Escape dismissal, compact overflow and sampled contrast verified. Screen-reader testing remains outstanding. |
| Hosted CI | Outstanding. No configured remote. |
