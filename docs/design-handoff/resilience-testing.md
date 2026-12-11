# Resilience testing design handoff

Extend the C2 visual system after a separate review. Use the existing sidebar, status badge language, table layout, IBM Plex typography and form patterns. The management API defines the screen behaviours. [Approved console](https://www.figma.com/design/OWPOpAhiDuIf6KR0ds1oRt?node-id=3-53), [resilience API](../resilience-testing.md#api)

| Screen | Content and interaction |
| --- | --- |
| Test suites | Show test count, stable IDs and saved suite revision. Support creating empty suites, browsing cases, importing/exporting YAML and deleting a suite. Explain that history remains available separately after deletion. |
| Test editor | Load target identifiers and the current scenario catalog. Show test limit, step limit and typed assertion fields. Keep drafts on validation errors. Review the saved suite and explicitly rebase before retrying an HTTP 412. |
| Execution plan | Show baseline, fault activation, observed application request steps, restoration, optional wait and verification in order. Review the saved suite revision before running. Show the difference between the target application and its proxied dependencies. |
| Running test | Show queued and running states, the saved plan and committed step results. Poll the run record or use lifecycle frames as an invalidation hint. A cancel action waits for a terminal result. |
| Assertion results | Show the expectation, its safe observation and the outcome. Use separate states for failed and inconclusive. Show when a correlated proxy capture or response was incomplete. |
| Run detail | Show run ID, captured revisions, test states, steps, timing, scenario fingerprint, bounded evidence, cleanup and completion. Show application and proxy evidence together with their distinct meaning. |
| Run history | Use the exclusive `before` cursor and display the latest retained results. Mark a previously viewed record unavailable if it has expired from retention. |
| Report export | Offer the terminal run’s JSON attachment only when a final result exists. |
| Recovery-required | Display the need to restart when the terminal state could not be written. Keep the last durable step results visible. After a recovered restart, show the interruption and cleanup status on the record. |

Show loading, empty, unavailable target setup, disabled actions, pending writes, stale revision, session expiry, stream disconnect and retention gaps. A second simultaneous admission receives a capacity conflict. A missing test or scenario after an edit requires reviewing the current catalog. An inconclusive result explains missing evidence rather than claiming success. No score, historical percentile or inferred retry sequence is available. The [example tests](../../examples/resilience/suite.yaml) illustrate a successful fallback and a failed application assertion under the same injected fault.
