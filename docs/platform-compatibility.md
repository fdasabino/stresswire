# Platform and browser verification

All release candidates target CGO-free executables containing the console, local fonts and licence notices. A build proves binary generation only. Runtime support requires installation and exercise on the target operating system.

| Target | Observed GitHub runner OS and label | Local archive | Runtime evidence |
| --- | --- | --- | --- |
| macOS arm64 | macOS 15.8.3, `macos-15` | Verified | Native hosted Go tests and onboarding. Local Go, CLI, proxy, SQLite, resilience, JSON/XML, management and Chrome workflows. |
| macOS amd64 | macOS 15.7.9, `macos-15-intel` | Verified | Native Intel hosted Go tests and onboarding. The packaged executable also passed the banking suite under Rosetta on the arm64 Mac. |
| Linux amd64 | Ubuntu 24.04.5 LTS, `ubuntu-24.04` | Verified | Native hosted Go tests, onboarding, Linux CI and browser jobs. Hosted packaging built and checked all five archives. |
| Linux arm64 | Ubuntu 24.04.5 LTS, `ubuntu-24.04-arm` | Verified | Native hosted Go tests and onboarding. The candidate passed Docker proxy, resilience and persistence checks in an arm64 Linux VM. |
| Windows amd64 | Windows Server 2025 Datacenter, build 26100, `windows-2025` | Verified | Native hosted Go tests and installed CLI onboarding. SQLite recovery and managed shutdown under context cancellation passed. State directory ACLs, browser launch and delivery of console control events remain unverified. |

The [hosted platform matrix](../.github/workflows/platforms.yml) runs on stabilization and release branch pushes and supports manual dispatch. It builds and checksums one archive set per run. Each native job checks its host OS and architecture, runs the CGO-free test suite and source onboarding, and then checks the checksum, executable identity and onboarding of its downloaded candidate archive. The primary Linux CI job runs race detection and fuzzing. On Windows, the CLI cancellation fixture uses context cancellation because Go cannot send `os.Interrupt` to a child process on that platform. Use a private local NTFS directory with operator-managed ACLs. The table above reflects v0.1.0 evidence. [Historical hosted platform run](https://github.com/fdasabino/stresswire/actions/runs/48844818962) · [Go signal documentation](https://go.dev/src/os/signal/doc.go)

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

The local Go, browser and resource observations were made on macOS 27.2.1. Hosted run details and the G1 compatibility status are recorded in the [Checkpoint G1 report](checkpoint-g1-report.md).
