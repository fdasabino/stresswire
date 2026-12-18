# Resilience testing

Use the [standalone test](first-resilience-test.md) for a single run. For retained runs, use `stresswire start --db FILE --targets path/to/targets.yaml`. The control plane stores suites and reports in the existing private SQLite database. Testing is opt-in. The startup target file contains a version and between one and 16 applications under test.

```yaml
version: 1
targets:
  - id: account-application
    base_url: http://127.0.0.1:8091
```

A target URL fixes scheme, authority and optional base path. A test refers to the target’s ID. Use a distinct application listener and point its downstream client at the existing Stresswire proxy. An application must explicitly forward the incoming `X-Stresswire-Test-Context` header on its relevant dependency calls. Capabilities are short-lived and scoped to one request step. Keep them out of application logging, framework tracing and other outbound calls. Stresswire consumes the header before upstream forwarding.

## Definitions

A YAML suite has `version: 1`, a lowercase `id`, and an ordered `tests` list. A test contains `id`, `target`, `timeout`, `steps` and an optional `intent`. A fault experiment also names a `scenario`. IDs use lowercase letters, digits, underscore and hyphen, begin with a letter, and are limited to 63 characters. Test IDs are unique within a suite. Timeouts use Go durations. Definitions are bounded to 32 KiB in both YAML and JSON. Unknown fields, duplicate keys, aliases, null YAML entries, multiple documents and unsupported versions are rejected. Author definitions with synthetic content and without secrets.

| Case intent | Meaning |
| --- | --- |
| `verified` | A pass establishes the configured application checks, the intended fault and subsequent communication with that dependency. Pair a `fault_injected` assertion with an application assertion in an active request step. Fault assertions target the scenario's service during activation. Include `recovered` in the final verify step. |
| `application_only` | A pass confirms the configured application assertions. With no scenario, supply one or more `request` steps. With a scenario, use the standard fault plan. Application-only plans use application assertions and need no dependency evidence. |
| `legacy` or omitted | The original plan and assertion rules apply. Past recorded results remain readable and retain their original meaning. Empty and null intent values are invalid. |

A standard fault plan starts with a `baseline` request, then `activate`, one or more `request` steps, `deactivate`, optional `wait` and a final `verify` request. Activation changes the private execution snapshot for that test. Request steps send one GET, HEAD or empty POST to an absolute, canonical application-relative path. Queries, escaped paths, fragments, supplied headers and bodies are excluded. Each request specifies a `timeout` up to 15 seconds and may include `observe_for` up to two seconds while the step's capability is still active. Allow an observation interval for asynchronous completion. The test timeout bounds all steps and observation waits. See the [verified banking suite](../examples/resilience/recipes/recipes.yaml) and [legacy retry example](../examples/resilience/suite.yaml).

For a verified case, a complete capture of a forwarded request or a different injected fault on the intended dependency can disprove the expected fault. Missing or incomplete observations can leave the result inconclusive. Recovery requires the intended fault first, then a completed fault-free forwarded response from that dependency without an upstream error, and an allowed application status. A failed application assertion remains a failure even when proxy evidence is inconclusive.

### What recovered proves

In a verified version 1 case, `recovered.statuses` applies to the **application** response. The proxy also needs complete evidence of the earlier expected fault and a subsequent fault-free forward to the same service with a completed response and no upstream error. A forwarded HTTP 3xx or 4xx can qualify. A transport failure or HTTP 5xx cannot supply that evidence.

For example, the bank can return 404 while the application still serves a cached balance with HTTP 200. With `statuses: [200]`, the recovery assertion can pass. To require a return to live data, include an application assertion in the final verify step, as in the [banking recipe](../examples/resilience/recipes/recipes.yaml).

```yaml
assertions:
  - {type: recovered, statuses: [200]}
  - {type: json_equals, pointer: /mode, value_json: '"live"'}
```

Interpret the evidence separately.

| Question | Evidence |
| --- | --- |
| Did communication resume? | A passing verified `recovered` assertion establishes the exchange described above. |
| Did the upstream return HTTP success? | Look for a completed, fault-free forwarded 2xx in the matching retained traffic event. The report's application status cannot answer this. If the event has expired, the assertion alone cannot establish 2xx. |
| Did the application resume the required business behaviour? | Check the explicit application assertions. Here the second assertion fails if the app still reports fallback mode. The banking recipe also checks the balance. A verified pass establishes only what the case checks. |

### Assertions

| Assertion type | Fields | Meaning |
| --- | --- | --- |
| `status_equals` | `status` | The application sent this exact status. |
| `status_in` | `statuses` | The application status belongs to an explicitly allowed set. |
| `duration_below` | `threshold` | The complete application HTTP exchange finished strictly below the threshold. Includes bounded body reading and excludes the observation interval. |
| `header_equals` | `header`, `value` | Exactly one value matches. The allowed names are Content-Type, Cache-Control, Retry-After and X-Test-Mode. |
| `json_equals` | `pointer`, `value_json` | An RFC 6901 field contains the encoded JSON scalar. Strings compare by decoded value. Numbers compare by their exact JSON representation, so `1.0` and `1` differ. |
| `json_exists` | `pointer` | The field exists, including an explicit JSON null. |
| `recovered` | `statuses` | In a verify step, the application returned an allowed response after a previously observed fault, and a dependency that experienced that fault responded during verification without an upstream error. Combine with content assertions for the intended recovery contract. |
| `fault_injected` | `service`, `fault` | An attributed proxy observation recorded the given fault. |
| `fault_within` | `service`, `fault`, `threshold` | Fault selection for the attributed request happened within the inclusive interval from the application request dispatch. Latency may coexist with a genuine upstream failure. |
| `dependency_received` | `service` | The proxy received upstream headers for an attributed request. A synthetic proxy response or a failed network dispatch provides no such evidence. |
| `requests_min`, `requests_max` | `service`, `count` | The inclusive bound holds for completed proxy requests attributed to this step and service. This includes synthetic responses. |
| `upstream_error` | `service` | An attributed event records an actual upstream error. |

A test can establish a configured count of attributable proxy completions. It cannot infer retry identity or order across concurrent calls. Counts cover only calls that propagate the capability, including calls inside the step’s declared observation window. Empty evidence is inconclusive, including for a zero maximum. An overfull capture or admitted request still running at window close makes proxy assertions inconclusive. The public ring can overwrite entries without affecting the private observation capture. JSON assertions use at most 64 KiB of response bytes. No observed raw bodies or header values enter durable reports.

Expand a recorded request step and choose **Look up traffic** on an observation to inspect its retained completion. Lookup requires an observation sampled in the saved run and the exact request ID in the same process’s event ring. Requests without a saved sample cannot be looked up from the run, including samples dropped from the report. An overwritten completion or a process restart makes the traffic event unavailable. Request IDs can repeat after restart. The saved observation and its assertion results remain available for the lifetime of the report.

## Dependency diagnostics

The report records each diagnostic with its case and step phase. A service-specific diagnosis may include the expected service, its captured completion count, one other service actually observed, or the expected and observed fault. Check the report's guidance for the code before changing a test. Missing attribution only establishes what the private window captured. Check the application's proxy URL, forwarding of the test context, and whether calls complete inside the configured observation window.

| What the runner recorded | How to investigate |
| --- | --- |
| No attributable completions for the expected service, or completions from a different service | Check the application's dependency URL, route selection and test-context forwarding. An unexpected service name comes from a captured request. |
| Complete evidence on the intended service without the expected fault | Check scenario activation, rule precedence and match, and fault probability. |
| Capture overflow or work still pending at scope close | Reduce traffic or retries when the capture overflows. For pending work, check asynchronous dependency calls and the observation duration. The pending count is measured at close. Later completions are outside this evidence window. |
| Missing recovery evidence | Review the earlier expected fault, deactivation, and the attributed response on the recovery step. |
| Report samples reduced | Use the captured count and recorded assertions. The sample display is smaller even when the execution capture was complete. |

These diagnostics explain the evidence already used by assertions. They do not change case intent, outcomes or exit codes. A passing application-only case does not require dependency evidence.

## State, ownership and limits

A run moves from queued to running, then to passed, failed, inconclusive, cancelled, timed out or execution error. An admission occupies the only slot until final persistence. Attempts to start a second run receive a conflict. Suite tests execute in their saved order. A run records individual test and step results. Assertion failures do not skip the recovery steps. An execution error or deadline can stop the affected test. Cancellation and overall deadline stop the run. Failure takes precedence over inconclusive assertions, while execution errors, deadlines and cancellation remain distinct.

Each run captures the exact suite revision and catalog revision. Test results record the test definition, scenario fingerprint and scenario’s service. Snapshots continue to use their captured service and scenario even if an operator edits or deletes them. Live requests retain the currently published operator configuration. Beginning a run with a scenario already active in the public catalog does not change it. Every test starts with fresh seeded streams. A seed supports controlled sequential replay subject to the application, fault rules and dependency inputs being reproducible.

Cleanup releases the scoped capability and cancels outstanding scoped work. The previous operator activation remains in place throughout. Restart recovers any unfinished record, marks it `execution_error` with `process_interrupted` and records `released_on_restart`. If final persistence fails, further admissions stop and run inspection indicates `recovery_required`. Restart is needed to reconcile persisted progress. The cleanup label reflects durable evidence, even though no live scenario was changed.

| Resource | Limit |
| --- | --- |
| Active admissions | One queued or running. |
| Suites and tests | 32 suites, up to 8 cases per suite and 16 steps per case. |
| Assertions | 8 per request step and 32 per case. |
| Wall-clock deadline | 2 minutes per run, 1 minute per test and 15 seconds per request. |
| Retry policy | The runner does not retry application requests. The synthetic application itself makes up to two dependency attempts. |
| Proxy capture | Up to 128 observations per request step. Reports show up to eight sampled observations plus counts and limitations. |
| Database | 48 MiB page ceiling, latest 64 run records and 64 definition revisions across suites. Current definitions remain available independently. Each persisted report is at most 256 KiB. |

When the encoded JSON report would exceed 256 KiB (262,144 bytes), storage reduces observation samples and marks the affected steps with `report_observation_samples_truncated`. It keeps representative fault, upstream error, and restored dependency samples when present. Sample reduction preserves correlated counts, recorded definitions, assertion outcomes, and cleanup.

If sample reduction cannot make a report fit, the run ends with `execution_error` and reason `report_size_limit`. It retains the progress that already fit when possible. The fallback report retains the case definitions and cleanup status and omits step results. Once that terminal record is saved, another run can start.

## API

These endpoints use the existing management origin, explicit credentials and browser security checks. JSON success payloads use the `data` envelope unless downloading the report. Errors use the management `error` envelope. A suite response has an ETag of the form `"suite-17"`. Use the latest reviewed ETag in `If-Match` on replacement, deletion, test edits and run admissions. Stale requests receive HTTP 412. A missing required revision receives 428. Suite IDs and test IDs cannot be renamed in place. A suite can be empty, but an empty suite cannot run.

| Operation | Endpoint under `/api/v1` |
| --- | --- |
| List startup target IDs | `GET /test-targets` |
| List or create suites | `GET /test-suites`, `POST /test-suites` |
| Read, replace or delete a suite | `GET`, `PUT`, `DELETE /test-suites/{id}` |
| List or create cases | `GET`, `POST /test-suites/{id}/tests` |
| Read, edit or delete a case | `GET`, `PUT`, `DELETE /test-suites/{id}/tests/{test}` |
| Validate, import or export portable YAML | `POST /test-definitions/validate`, `POST /test-definitions/import`, `GET /test-suites/{id}/export` |
| Start suite or individual test | `POST /test-suites/{id}/run`, `POST /test-suites/{id}/tests/{test}/run` |
| List recent history | `GET /test-runs?limit=25&before=17` |
| Inspect execution and nested assertions | `GET /test-runs/{run}` |
| Request cancellation | `POST /test-runs/{run}/cancel` |
| Download a terminal JSON report | `GET /test-runs/{run}/report` |
| Download a terminal JUnit report | `GET /test-runs/{run}/report/junit` |
| Look up a retained completion for a sampled observation | `GET /test-runs/{run}/traffic/{request}` |

Starting and requesting cancellation return HTTP 202. Follow the run’s ID or Location and wait for a terminal state. Starting with stale suite definitions fails even if the config revision did not change. An aborted or lost admission response can leave a valid run. Use history to reconcile before retrying. `GET /test-runs` orders newest first and uses the exclusive `next_before` cursor. Add `view=summary` for the recorded start time, case ID or count, distinct intents and assertion totals. The console uses this projection once per history page load and refreshes the newest page on run events. At capacity, new admissions evict old terminal history. Deleting a suite preserves its retained runs.

Both downloads require a terminal state and return 409 while the run is queued or running. The JSON attachment contains the run without an API envelope. The JUnit attachment uses the same formatter as the CLI. Associated traffic returns the redacted completion in the JSON `data` envelope and returns 404 if the run, sampled observation or retained completion is unavailable.

JSON authoring uses the same fields as the YAML definitions. YAML import accepts creation without If-Match, or replacement with an explicit suite revision. An existing name without an If-Match precondition is a conflict. See the [OpenAPI contract](openapi.json), [event protocol](event-stream.md) and [threat model](../SECURITY.md).
