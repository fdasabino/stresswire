# ADR 0006 · Isolate test activation and capture attributable evidence

Status: Accepted design for Checkpoint D

## Definitions and authority

A suite contains versioned named tests. Each test names an application target from a trusted startup-only allowlist and describes an ordered plan. YAML version 1 is portable and stores target identifiers rather than URLs. The authenticated API uses suite-level strong ETags for edits, including edits to a single test. Execution records capture the full test plan and the catalog revision and fingerprint of each referenced scenario. The engine is independent of the management transport and the browser.

## Scenario isolation and recovery

At admission, capture one immutable catalog view. Compile a baseline snapshot with all scenarios disabled, and a private snapshot with only the scenario selected by the plan enabled. Neither snapshot is published as the live catalog. Within each test, revisiting the same activated snapshot preserves its seed stream. Each test starts with fresh streams. Live routes, active scenarios, operator changes and in-flight production-style traffic are unaffected.

To enter a private snapshot, the application under test must propagate the current HTTP step's random capability in `X-Stresswire-Test-Context` to dependency calls through Stresswire. The proxy consumes it and does not send it downstream. The same listener accepts regular proxy requests without the capability. Requests carrying invalid, stale or duplicated capabilities are rejected. The capability is restricted to that step, is never recorded, and is delivered only to the explicitly configured application. A captured catalog, including subsequently deleted services, remains valid for the duration of a run. Configure application side effects and isolated test data separately.

A run owns one serial execution slot. It can activate only its private snapshot. Cleanup releases the private capability, terminates scoped requests, and discards private scenarios and streams. A process restart destroys all capabilities and snapshots. No persisted operator activation needs restoration. Crash recovery marks queued and running records as interrupted and records release on restart. A durable write failure stops new run admission until restart if the terminal state could not be saved.

## Evidence and bounds

Correlate observations by possession of the capability, never by timestamps alone. The observer retains bounded redacted completions beside the proxy. This avoids dependence on unrelated traffic and on retention in the public recent-event ring. Observation windows are explicitly bounded. An overflowing capture or an unfinished request can invalidate a result. An empty capture cannot prove a count of zero. Evidence is valid only for calls carrying the step capability. Correlation does not prove that the application propagated it on every call or that two observed requests were retries of one particular application operation.

Evaluate application status, latency, selected headers and exact JSON scalar predicates in bounded memory. Persist status, durations, counts, flags and assertion outcomes. Avoid storing actual response headers, JSON field values, request paths, bodies or capability material. Terminal assertion failure, insufficient evidence, process errors, cancellation and timeout are distinct outcomes. JSON is the authoritative report. [ADR 0007](0007-command-line-and-headless-tests.md) defines the later JUnit projection for CI.

Use schema migration 2 to add portable test definitions, revision metadata and bounded run history. The data plane has no SQLite or runner dependency. Writes to SQLite occur before execution admission and at bounded progress checkpoints. Test lifecycle events are redacted hints. The durable run record is authoritative.

The management history summary projects case identifiers, intent, timestamps and assertion counts from durable reports. The console reads the full record when a user opens an individual run. For traffic lookup, the runner remembers which retained run IDs were admitted in its process. Management requires both a saved observation and its exact request ID in that process's bounded event ring. Previous-process or overwritten completions are unavailable. Lookup supplements the saved evidence and does not participate in assertion evaluation or persist additional traffic data.

## E1 case intent and compatibility

Extend suite version 1 and the management API additively. A case accepts `intent: verified`, `intent: application_only` or `intent: legacy`. An omitted intent follows the same validation, execution and assertion rules as the original format. Each newly admitted run records the effective intent on every case. The combination of intent and existing case state determines the claim. A run-level `passed` means every case met its own contract. It does not certify every case as verified.

A verified case uses the existing baseline, activation, request, deactivation and verify phases. An active request must pair an expected `fault_injected` assertion on the scenario's dependency with an application assertion in that same request. Fault assertions in a verified case refer to the active phase and that dependency. The final verify step requires an explicit `recovered` assertion. Recovery requires a prior passing expected fault assertion, a completed fault-free forwarded response from the same dependency without an upstream error, and an allowed application status. An observed application status outside that allowed set fails even when dependency evidence is missing.

A complete capture of a request that was forwarded or received a different fault on the intended service can disprove an expected fault. A synthetic fault requires recorded response injection. A latency fault uses the recorded cancellable delay selection. Missing attributed calls, incomplete capture and an interrupted expected synthetic response are inconclusive when they cannot establish the assertion. Evaluate all application assertions independently. Failure continues to take precedence over inconclusive assertions, with existing cancellation, deadline and execution error handling.

An application-only case uses application assertions. It can keep the existing scenario phases to exercise an application response under a configured fault, or omit its scenario and run one or more HTTP request steps on the private baseline. The latter plan has no activation. Existing targets, request limits, trust boundaries and scoped cleanup apply in both forms.

The report stores the case intent alongside its state, with no new suite, API, report or SQLite version. Preserve historical serialized records with absent intent and their original outcomes. Treat the absence as a historical record using the original contract. JUnit adds case intent and state as suite properties where recorded. JSON, JUnit and the API read the same persisted outcome and the CLI retains its published exit codes. Evaluate against the full bounded capture before sampling or storage compaction. Report sample limits have their own marker and are independent of a gap in attribution or capture. The existing irreducible report-size failure path and cleanup contract still apply.
