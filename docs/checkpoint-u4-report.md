# Stresswire v0.3.0 · U4 acceptance report

16 December 2026

The complete U4 visual review is approved. The original review covered 12 application states. The resilience review added 11 desktop and compact pairs and six supporting compact captures. Final engineering work preserves the approved design.

## Resilience review

The gallery pairs the desktop and compact views. The browser captured the actual editor and execution workflow against a fresh managed database and synthetic banking services. Full-page captures extend below the viewport. The compact action-bar captures show the actual viewport after scrolling to the checked control.

| Screen | Evidence |
| --- | --- |
| Suite catalog | Case counts, effective intent and definition revisions for three saved suites. |
| Guided test authoring | Step progress and paired application and fault checks on the request step. |
| Advanced assertion editor | A selected fault assertion with its type, dependency and expected fault. |
| Execution confirmation | The experiment review and the action that admits the run. The confirmation opens before the admission request. |
| Active execution | Four persisted steps and a pending recovery wait on a real synthetic run. |
| Run history | Separate intent and outcome fields, assertion totals, and an exclusive cursor to the older page. |
| Verified resilience report | A passing fallback under injected HTTP 503 and a passing recovery check on the same dependency. |
| Failed report | Application status failed while the fault and recovery assertions passed. |
| Inconclusive report | The application returned HTTP 200 without attributable evidence of the expected fault. |
| Application-only result | The direct request passed its application checks. |
| Mixed-suite result | Verified, application-only and legacy cases retained their own intents and outcomes. |

## Approved backlog

| Item | Resolution |
| --- | --- |
| Primary actions and supporting information | Pages align their actions with the heading. Scenario activation and editing share a catalog row. Request inspection groups HTTP status, injection and dispatch before metadata. |
| Desktop space use | The rail is 192 px at desktop, down from 216 px. The traffic table uses the available width until an inspector is open. The scenarios catalog uses one list for state, rules and actions. |
| Compact navigation | All seven destinations, connection state and End session fit in a 145 px shell at 320 and 390 CSS pixels. The previous shell measured about 211 px at 390. |
| Assertion editor density | Guided checks group related assertions. Advanced authoring places the fields for one selected assertion together and stacks them at the narrowest width. |
| Typographic hierarchy | Shared page and section headings, labels and supporting text have distinct treatments. IBM Plex remains the console type family, with mono used for identifiers, paths and measurements. |
| Workflow progress | Guided authoring shows the selected step and total. Active reports distinguish saved steps, the next step and queued steps. Intent and established outcomes have separate labels. |

## Accessibility and responsive verification

- Browser smoke checks desktop, intermediate (1024, 900 and 768 CSS pixels), 390 and practical 320 CSS pixel widths through the console, including resilience authoring, history and a completed report. Chromium uses actual 200% page zoom on a 1440 px window and checks the resulting 720 CSS px layout. At intermediate widths, the traffic inspector stacks and history switches to its record layout before either table would overflow.
- Keyboard checks exercise the skip link, visible focus, main-region focus on navigation, dialog Escape and focus return, and invalid-bootstrap error association and focus restoration. Status text identifies connection and recorded run state in live regions. Sampled contrast ratios are 6.41:1 for muted text on canvas, 7.55:1 for primary button text, 8.93:1 for navigation text on the rail, 3.66:1 for the input border on white, and 5.73:1 for the focus outline on white.
- At 320 and 390 CSS pixels, the service save bar, scenario save bar, guided and advanced test action bars, save confirmation and execution confirmation were checked after scrolling. The tested fields, last assertion actions, save checkbox and final execution guidance could be brought fully into view above their bars. Hit-testing confirmed reachability of the checked authoring controls. The compact viewport screenshots show the controls alongside the bars.
- A 261-character synthetic proxy URL and a 264-character loopback upstream URL wrapped within both compact viewports. The proxy URL wrapped in the draft preview and saved details, the upstream URL wrapped in saved details, and Copy returned the exact full proxy URL. The URL check sent zero upstream requests.

- Session tests exercise expiry and reauthentication, reconnect while a run is active, and report retention after process restart. Run and traffic summaries round elapsed durations. Technical request details, expanded run and step details, and exports retain the original values.

## Engineering and browser regressions

All commands below exited 0 on macOS 27.3 arm64 with Go 1.27.5 and Node 26.7.0. Hosted CI independently runs the required verification and browser jobs.

| Check | Result |
| --- | --- |
| `make verify` | Formatting, vet, unit and integration suites, race detection, six fuzz targets and executable build passed. |
| `make web-verify` | 17 frontend tests, TypeScript, OpenAPI type generation and reproducible embedded assets passed. |
| Targeted Go regressions | OpenAPI and browser authorization contracts, request redaction, retained CLI reports, and report-size bounds and slot recovery passed. |
| `make vuln` and `npm --prefix web audit` | Both scans reported zero vulnerabilities in their checked scope. |
| `CGO_ENABLED=0 make smoke-managed smoke-resilience smoke-cli` | Managed smoke returned unauthenticated 401, forwarded 200, injected 503, genuine upstream 503 and restored 200. The counter sample recorded 3 requests, 2 forwards, 1 injection and 1 genuine upstream error. Graceful and forced restart recovery passed. Isolated runs and CLI fixtures preserved expected assertion states, exit codes, JSON/JUnit output and cleanup. |
| `make smoke-browser` and Playwright compatibility smoke | Chrome 159, Chromium 160, Firefox 162 and WebKit 27.2 passed login, drafts, conflicts, traffic, YAML transfer, cancellation, stream reconnect, restart retention and logout. |
| Onboarding and resilience authoring journeys | Both widths passed. Onboarding observed four upstream requests per fixture with zero automatic probes. Authoring exercised nine runs per width and checked saved assertions, matching CLI JUnit, exact retained-event lookup and one lightweight summary GET per history page. The eight-row page measured 2,844 bytes and the older one-row page 360 bytes at both widths. |
| `make workload benchmark BENCH_COUNT=1` | File and managed workloads each observed 10,000 requests over 16 workers, 9,221 forwards, 779 injected faults, 2,500 upstream errors and zero cancellations. Managed mode recorded 10 configuration edits, 10,010 events and 8,986 overwrites. One one-second benchmark sample per case passed on Apple M5, darwin/arm64, with `GOMAXPROCS=10`. |

## U3 baseline

U3 closure shipped in merge commit `40c78409e75f212d8e9a37c8153ef0eda6b90517`. Pre-merge CI and the resilience example passed, and both required post-merge jobs passed on that exact commit. [U3 closure PR #15](https://github.com/fdasabino/stresswire/pull/15) · [PR CI](https://github.com/fdasabino/stresswire/actions/runs/49824048297) · [Post-merge CI](https://github.com/fdasabino/stresswire/actions/runs/49825127978)

## Outstanding limits

- Native screen-reader sessions, physical touch devices, a full keyboard-only walkthrough, and a complete contrast sweep remain unverified. Keep formal B3 beta acceptance as a separate gate.
- Retained traffic lookup is limited to samples present in a saved run and matching events still held by the same process. Restart, eviction or omitted samples can make lookup unavailable while the report remains authoritative.
- E3, D4 and Finton integration remain deferred.
