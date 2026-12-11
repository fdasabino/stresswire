# Resilience testing design handoff

The D2 resilience console extends the approved C2 console. The D2 layouts received separate visual approval before implementation. This handoff records the approved layouts and the API behavior they represent. [Approved console](https://www.figma.com/design/OWPOpAhiDuIf6KR0ds1oRt?node-id=3-53), [resilience API](../resilience-testing.md#api)

## Review material

The dedicated [D2 Figma review page](https://www.figma.com/design/OWPOpAhiDuIf6KR0ds1oRt?node-id=12-98) contains 13 editable frames. It reuses the approved local button and status components and the existing colour variables. Sample counts and timings illustrate the layouts using synthetic examples.

| Desktop at 1,440 px | Compact at 390 px |
| --- | --- |
| [Suites](d2-review/desktop-suites.png) | [Structured editor](d2-review/compact-editor.png) |
| [Structured editor](d2-review/desktop-editor.png) | [Inconclusive run detail](d2-review/compact-inconclusive.png) |
| [History](d2-review/desktop-history.png) | |
| [Executing](d2-review/desktop-running.png) | |
| [Failed with fault evidence](d2-review/desktop-failed.png) | |
| [Inconclusive](d2-review/desktop-inconclusive.png) | |
| [YAML transfer](d2-review/desktop-yaml.png) | |

The embedded console was also captured from the running executable. [Desktop editor](d2-browser/desktop-test-editor.png), [desktop run progress](d2-browser/desktop-running.png), [desktop failed run](d2-browser/desktop-failed-run.png), [compact editor](d2-browser/compact-test-editor.png), [compact inconclusive run](d2-browser/compact-inconclusive-run.png)

## Navigation and screen inventory

Use one **Resilience** entry in the existing navigation between Scenarios and Live traffic. Keep **Suites** and **Run history** inside the section. Links from the overview and individual suites should open the relevant detail route directly. Use the existing page headings, back navigation, tables, dialogs, labels and status badges. At compact widths, preserve the current wrapped navigation. Use stacked, labelled records for wide resilience tables and a single column for the plan and evidence panels.

| Route under `/app` | Screen and actions |
| --- | --- |
| `/resilience` | List suites with actual case counts and saved revisions. Create an empty suite and link to YAML transfer. Keep empty suites visible. |
| `/resilience/suites/{suite}` | Show test cases in saved order. Open, add or delete a case. Run the entire saved suite, export YAML or confirm deleting the suite. Explain that retained history survives suite deletion. |
| `/resilience/suites/{suite}/edit` | Manage case order. The suite identifier is immutable. Show and protect the reviewed suite revision. |
| `/resilience/suites/{suite}/tests/{test}` | Read the exact saved execution plan and its application target, dependency scenario, timeouts and assertions. Start the individual test with the reviewed suite ETag. |
| `/resilience/suites/{suite}/tests/{test}/edit` | Edit one case using the ordered plan and selected-step inspector. Use the same form for a new case at a reserved, separate route. |
| `/resilience/transfer` | Preview and validate YAML. Create a suite or review and explicitly confirm replacement of an existing definition. Select a saved suite to export. |
| `/resilience/history` | Browse the latest 64 retained runs using the exclusive `before` cursor. Use persisted detail data for case names and assertion summaries on the visible page. |
| `/resilience/runs/{run}` | Show the captured definition, durable progress, a selectable ordered timeline, application and proxy evidence, safe assertion comparisons and cleanup. Offer cancellation for an active run and JSON download for a terminal run. |
| Existing overview | Append one compact resilience section below request outcomes. Link to the active or most recent persisted run when available. |

## API integration

The TypeScript contract is generated from [OpenAPI 1.2.0](../openapi.json). Reuse the current authenticated same-origin client and session lifecycle. Suite edits and run admissions use the reviewed `"suite-<revision>"` ETag. The header bar’s catalog revision and a suite’s definition revision have separate labels. A 412 keeps the draft intact and offers a review of the latest saved resource before an explicit retry. The per-resource identifier is stable on a replace. Follow the [definition rules and limits](../resilience-testing.md#definitions).

| Interface area | API operations and authority |
| --- | --- |
| Suite list and editing | `GET` and `POST /test-suites`, plus `GET`, `PUT` and `DELETE /test-suites/{id}`. |
| Case list and editing | The console reads case definitions from `GET /test-suites/{id}` alongside the suite ETag. It uses `POST /test-suites/{id}/tests` and `PUT` and `DELETE /test-suites/{id}/tests/{test}` for writes. Clients can also use the case list and detail GET routes. |
| Target and scenario context | `GET /test-targets` returns allowlisted IDs. The existing managed catalog supplies scenario and service references. Present the application identifier separately from the dependency scenario. |
| Portable definition transfer | Validate through `POST /test-definitions/validate`. Import through `POST /test-definitions/import`. Download the saved definition through `GET /test-suites/{id}/export`. |
| Run admission & cancellation | `POST /test-suites/{id}/run` or `POST /test-suites/{id}/tests/{test}/run`. A 202 returns the canonical run ID. Pending admission disables the controls. A capacity conflict directs the operator to the active run. `POST /test-runs/{run}/cancel` requests cancellation. |
| History & evidence | `GET /test-runs` supplies summary metadata. `GET /test-runs/{run}` supplies the exact recorded tests, steps and results. `GET /test-runs/{run}/report` supplies the terminal JSON attachment. |

Use `test_run_changed` frames as refresh hints. Refresh active details periodically, including when streaming is disconnected. Reconcile from persisted data on reconnect, a retention gap or a process reset. Display the last saved steps. A next unrecorded step is a hint based on the saved plan. A cancellation response leaves the last persisted outcome visible until the runner records a terminal state. If an admission response is lost, check history before offering a retry. The runner admits one run at a time.

## Plan editor and evidence

Render required phases in order. **Baseline** sends an application request before fault activation. The active phase can contain multiple request steps. **Restore dependency** deactivates the private scenario. The optional **Recovery wait** precedes the final **Verify recovery** request. Show typed fields for the selected step and permit movement where the plan remains valid. The editable request fields are method, application-relative path, request timeout and observation window. The wait step takes a duration. The [example tests](../../examples/resilience/suite.yaml) exercise a fallback and recovery and a failed application assertion under the same fault.

Use all 13 implemented assertion types. The inspection pane groups status equals, status in set, duration below, header equals, JSON equals and JSON exists as application assertions. Recovery is available in verification. Fault injected, fault within interval, dependency received, minimum requests, maximum requests and genuine upstream error are proxy assertions. Use the selected type to determine which fields are relevant. The [assertion reference](../resilience-testing.md#definitions) has the exact fields and bounds.

Place capability help beside the application target and scenario controls. Show the header name `X-Stresswire-Test-Context` and link to the [local example](../../examples/resilience/README.md). Explain that the application must forward the incoming capability on relevant downstream calls through Stresswire. Missing propagation can make evidence inconclusive. The interface never needs the capability value.

Use distinct text labels for **Passed**, **Failed**, **Inconclusive**, **Cancelled**, **Timed out**, and **Execution error**. **Queued** and **Running** remain intermediate states. Show the application’s status or time and attributed proxy observations in distinct groups. An injected fault can pass its assertion while the application response fails a different assertion. Use only safe, authored expectations and persisted status, count and duration observations. Show limits or absent observations beside the affected assertions. Use the recorded definition revision and historical test name regardless of the current catalog state.

## Interaction and accessibility states

- Show loading and empty suites or empty history separately. An empty suite cannot run. A missing target or scenario names the missing identifier and explains the correction. Targets are maintained in the startup allowlist. Inline validation points to the affected definition or step and retains the draft.
- Use native labels, buttons and selects. Preserve the shell skip link and main-heading focus on navigation. Group actions with their names and labels. Keep focus in destructive confirmation dialogs and return it to the originating control when dismissed. Keyboard users can move steps through buttons as well as navigate the timeline. Use visible focus and status text alongside colour.
- Announce committed state changes politely. Keep the elapsed timer out of the live announcement region. Connect expiry to the existing sign-in flow. Preserve the report route for a fresh sign-in and avoid replaying a write after credential expiry.
- A disconnected stream leaves persisted material readable and names which information may be stale. After a process restart, distinguish an interrupted run from an assertion failure. Show recovery-required cleanup next to the saved state. A missing historical run gets a specific retention message and a link back to history.
- Use the existing error, warning and neutral components for API failures, stale revisions and evidence gaps. Successful fault injection, passed assertions and the final run outcome have independent indicators.
