# Platform and browser verification

All release candidates target CGO-free executables containing the console, local fonts and licence notices. A build proves binary generation only. Runtime support requires installation and exercise on the target operating system.

| Platform | Local cross-build | Runtime evidence |
| --- | --- | --- |
| macOS arm64 | Built | Native Go, CLI, proxy, SQLite, resilience, JSON/XML, management and Chrome workflows. |
| macOS amd64 | Built | The packaged executable reported its version and passed the banking suite under Rosetta on the arm64 Mac. Native Intel execution awaits the corrected hosted matrix. |
| Linux amd64 | Built | Checkpoint F passed native hosted CI and browser jobs. The G1 matrix is pending. |
| Linux arm64 | Built | The candidate passed the Docker proxy, resilience and persistence checks in a native-architecture Linux VM. The full hosted suite is pending. |
| Windows amd64 | Built | Native Windows execution is pending. State directory ACLs, browser launch and delivery of console control events remain unverified. |

The [hosted platform matrix](../.github/workflows/platforms.yml) runs on pushes to `feature/checkpoint-g` and supports manual dispatch. It checks the Go host platform before running the CGO-free Go suite and source onboarding. The primary Linux CI job runs race detection and fuzzing. The matrix runs the cross-platform Go checks for managed shutdown and permissions. On Windows, the CLI cancellation fixture uses context cancellation because Go cannot send `os.Interrupt` to a child process on that platform. Actual Windows console events and ACL privacy require native checks. [GitHub-hosted runner labels](https://docs.github.com/en/actions/reference/runners/github-hosted-runners), [Go signal documentation](https://go.dev/src/os/signal/doc.go)

## Browser matrix

The [console smoke driver](../tests/browser/smoke.mjs) supports installed Chrome and the checksum-locked Playwright Chromium, Firefox and WebKit engines. The cross-engine driver exercises the same local test fixture and workflows. WebKit validation is a distinct check from actual Safari.

| Browser | Status |
| --- | --- |
| Installed Chrome | Installed Chrome 159 passed the real management and resilience browser smoke. |
| Playwright Chromium | Chromium 160.0.8195.19 passed the cross-engine smoke. |
| Playwright Firefox | Firefox 162.0 passed all flows and cleanup in the final rerun. |
| Playwright WebKit | WebKit 27.2 passed after preserving the exact Origin policy and isolating Playwright’s screenshot instrumentation in the test harness. |
| Safari | Installed on the local Mac. Native Safari automation and assistive-technology verification remain outstanding. |

The smoke journeys cover bootstrap and session invalidation, service and scenario CRUD, stale revisions, live traffic, resilience definition editing, YAML replacement, progress, evidence, retained JSON downloads, stream reconnect, and completed history after a process restart. The browser tests target representative acceptance flows. Browser-level report expiry and timed session expiry during a running test remain distinct from storage and session unit coverage. [Playwright browser differences](https://playwright.dev/docs/browsers)

Local screenshots and raw smoke logs are available in the ignored `dist/checkpoint-f-evidence/` directory on this workstation. The local Go, browser and resource observations were made on macOS 27.2.1. Hosted run details and the G1 compatibility status are recorded in the [Checkpoint G1 report](checkpoint-g1-report.md).
