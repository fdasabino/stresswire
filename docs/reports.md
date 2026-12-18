# Resilience reports

Add `--json report.json --junit report.xml` to a [standalone test](integration-recipes.md#run-locally) or use the [authenticated report command](cli.md#run-tests) for a retained run. Output files are create-only. A failed assertion still produces reports. Startup or admission failures before a run is acknowledged have no durable report. When the CLI loses connectivity, the managed process may retain a report that can be exported later.

In the console, open a terminal run from Run history and select **Download JSON** or **Download JUnit**. Both downloads use the saved run and the authenticated management session. JUnit uses the CLI formatter.

## What passed?

Read each JSON `tests[]` entry or the corresponding JUnit case properties. The **intent** describes the requested proof. The **state** records the result.

| Intent on a passing case | Established outcome |
| --- | --- |
| `verified` | Configured application checks, attributed fault and subsequent communication with the same dependency |
| `application_only` | Configured application assertions only |
| `legacy` or historical missing field | Original assertions under the original rules. Keep the recorded classification. |

Check each case separately in a mixed suite. A [passing recovery assertion](resilience-testing.md#what-recovered-proves) can include an upstream 404. The observed status on that assertion belongs to the application. A failed assertion and inconclusive recovery can coexist. For [CI](ci-resilience.md), preserve the original test exit and check cleanup even when export succeeds.

## JSON

JSON is the existing Checkpoint D persisted record. It contains the run and suite IDs, captured definition and catalog revisions, timestamps, state, duration, and scoped cleanup. Those revisions identify the inputs to a run. The exported JSON record currently has no standalone report-format version. Cases retain their original definitions, ordered steps, assertion results, redacted observations, and evidence limitations. Observation samples can be reduced to fit the report limit. Use the correlated count and `report_observation_samples_truncated` limitation to interpret a shorter sample list. Duration strings use Go’s duration notation. See the [run schema](openapi.json) and [resilience evidence contract](resilience-testing.md).

New run records include each case's `intent` and `state`. Read `intent: verified` paired with `state: passed` as a pass for the configured assertions. Inspect the final application checks before concluding that business behaviour recovered. A passing run can contain different intents. Reports recorded before intent was introduced lack the field and retain their original outcomes. Sample reduction does not change established assertions, counts, case intent or cleanup. A capture gap can make required evidence inconclusive.

New records can also include `evidence.diagnostics` and `evidence.capture` on a step. Each diagnostic has a stable `code` and any relevant service, fault and service count. `evidence.correlated` is the number of captured completions. When present, `capture.overflow` counts completions dropped at the private capture limit and `capture.pending` counts admitted calls unfinished at close. Recorded samples can be fewer than captured completions without either gap. The run lists troubleshooting actions in `diagnostic_guidance`, keyed by diagnostic code. Guide entries are reference text. The step's diagnostic list identifies observed conditions. Earlier reports retain their original fields and outcomes. See [dependency diagnostics](resilience-testing.md#dependency-diagnostics).

## JUnit XML

The XML is a projection for CI consumers. A test suite represents one run. Each recorded assertion is a test case under the suite and test identifier, with phase and ordinal in the case name. The execution case supplies available test duration. Suite properties carry the run ID, definition and catalog revisions, outcome and cleanup. The `report_observation_samples_truncated` property is `true` when any step reports reduced samples. Recovery and injected-fault assertions retain their type and outcome in their test cases.

Where case intent was recorded, `case.<id>.intent` and `case.<id>.outcome` carry the same intent and state as JSON. Older records omit these properties.

When a step has diagnostics, `case.<id>.step.<ordinal>.diagnostics` is a JSON object in an XML suite property. It includes `phase`, `correlated`, `samples`, the optional `capture` counts and the same diagnostic objects as JSON. Step ordinals start at one. `diagnostic_guidance.<code>` properties carry the corresponding guidance. The `test` command prints the diagnostic codes, facts and next checks to stderr, leaving stdout available for reports.

| Result | XML representation |
| --- | --- |
| Passed | Test case without a failure or error. |
| Failed assertion | `failure`. |
| Required evidence inconclusive | `error` with type `inconclusive`. |
| Execution error | `error` with type `execution_error`. |
| Cancelled or timed out | `error` with type `cancelled` or `timed_out`. Pending cases are represented as incomplete execution. |
| Cleanup unconfirmed | Separate `cleanup` case with type `cleanup_failure`. |

A CLI deadline can cancel a durable engine run. Its XML and JSON retain the recorded cancellation and the CLI returns 124. An external standalone teardown failure appears in the XML cleanup case and the CLI returns 5. JSON remains the authoritative engine record. Always gate CI on the CLI exit code rather than report presence or an XML parser’s interpretation of incomplete work.

Managed mode retains up to 64 runs. When earlier history expires, its report endpoint returns 404. Standalone reports survive teardown only at the output destinations the caller selected.

The 256 KiB storage limit applies to the encoded JSON record in SQLite. An irreducible report produces an execution error with JSON reason `report_size_limit` and a JUnit run-outcome error. The fallback report may omit step results.

The reports omit raw request and response data, observed header values, secret URL parameters and capability tokens. XML uses fixed redacted explanations for errors and failures. JSON contains the authored definition, including expected scalar and header values. Keep secrets out of definitions and protect stored reports as project artifacts.
