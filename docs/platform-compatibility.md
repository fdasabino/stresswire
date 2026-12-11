# Platform and browser verification

All release candidates target CGO-free executables containing the console, local fonts and licence notices. A build proves binary generation only. Runtime support requires installation and exercise on the target operating system.

| Platform | Local cross-build | Runtime evidence |
| --- | --- | --- |
| macOS arm64 | Built | Native Go, CLI, proxy, SQLite, resilience, JSON/XML, management and Chrome workflows. |
| macOS amd64 | Built | `version`, offline configuration validation and the packaged banking suite passed under Rosetta on the arm64 Mac. Native Intel environment unavailable locally. |
| Linux amd64 | Built | Hosted native execution pending. |
| Linux arm64 | Built | Native host checks pending. Docker verification, where run, applies only to the engine architecture. |
| Windows amd64 | Built | Native Windows environment unavailable locally. Token directory ACLs and browser launch remain unverified. |

The [manual hosted platform matrix](../.github/workflows/platforms.yml) installs and exercises the CGO-free executable on the five corresponding runner labels. The primary Linux job runs the full race and fuzz suites. Windows signal behavior, browser launch and ACL review require targeted native checks in addition to the matrix. [GitHub-hosted runner labels](https://docs.github.com/en/actions/reference/runners/github-hosted-runners)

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

Local screenshots and raw smoke logs are available in the ignored `dist/checkpoint-f-evidence/` directory on this workstation. The Go, browser and resource observations in this report were made on macOS 27.2.1.
