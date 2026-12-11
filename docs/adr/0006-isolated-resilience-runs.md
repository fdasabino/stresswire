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
