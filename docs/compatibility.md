# Compatibility contracts

[v0.4.0](release-publication-v0.4.0.md) is the published reference for the CLI, API and exports. The behavior below describes the existing interfaces. The policy applies to published interfaces through beta. No new format is introduced.

## Change policy

- Preserve valid published inputs, defaults, result meanings, exit numbers and supported upgrade paths. Match the console to its embedded server. Test a released client against the new server for the operations claimed below. Do not infer arbitrary version interoperability from a shared API prefix.
- Check every addition against real readers. The [Go decoder](../internal/config/json.go) used for stored records and CLI reports rejects unknown members. Even optional response fields or new enum values can break consumers. Treat stricter validation of previously valid input, changed defaults, removed flags, type changes and reinterpretation of evidence as potentially breaking.
- Announce a deprecation in published release notes with affected versions, replacement, migration example, rollback and earliest removal. Keep the deprecated form working through at least one subsequent published minor release. For example, notice in v0.9.0 requires support throughout v0.10.x if v0.10.0 is the next published minor. Branches, unpublished builds, patch releases and elapsed time do not satisfy the notice period. Removal requires explicit review. No removals are scheduled.
- Only a critical security or data-integrity fix can shorten this period. Before shipping an exception, record why waiting is unsafe, the affected versions, the narrowest necessary change and the approval decision. Publish operator guidance with the release, including impact, mitigation, migration and safe restore or rollback steps.
- Use an explicit new contract for incompatible formats or assertion semantics. Never upgrade the meaning of recorded results in place. Help wording, diagnostic prose, timings, private Go types, SQL table layout and byte ordering of serialized object keys are outside the compatibility promise.

## Commands and inputs

The [CLI reference](cli.md) defines the flags and defaults. The [upgrade check](../tests/cli/upgrade.py) compares flag names for each command with the actual released binary. The tests below check behavior. Maintainers of the listed components own the corresponding comparisons.

| Command | Contract and negative control | Owner and executable evidence |
|---|---|---|
| help, version | Command help and machine-readable build information. Unversioned builds can omit identity fields. Unknown commands exit 2. | CLI · TestCLIHelpValidationAndInitialization |
| init, validate | Create-only project files. Both executables must accept the reference project and reject unsupported file versions. | CLI and configuration · TestCLIHelpValidationAndInitialization, upgrade.py |
| start | File mode reads startup YAML. Managed mode uses SQLite after initial seeding. Preserve leading -config and -db and the -test-targets alias. Reject non-loopback management binding. | Command · TestManagedGracefulShutdown, TestManagedBindingRejectsNonLoopback, upgrade.py |
| status, ui | Direct numeric loopback and explicit token file. Preserve status JSON and manual code entry. Reject redirects and keep credentials out of URLs. | CLI and management · TestCLIManagementCredentialBoundaries, TestBrowserSessionLifecycle |
| demo | Verified outage exits 0. Missing context exits 3. Preserve isolated cleanup and create-only exports. | CLI · TestDemo, TestDemoInvalidAndReserved, TestDemoBrokenExport |
| test | Standalone and managed execution, stdout reports, stderr diagnostics and no admission retry on an uncertain response. | CLI · TestCLIStandalone, TestCLIManagedAdmissionIsNeverRetried, TestCLIManagedRunAndRetainedReport |
| report | A successful export exits 0 even for a failed or inconclusive run. Preserve JSON and JUnit and reject unavailable history. | CLI and resilience · TestCLIManagedRunAndRetainedReport, TestOpenAPIResilience, upgrade.py |

[Proxy YAML](configuration.md) is unversioned. Continue accepting the Checkpoint A format, strict single-document validation, defaults, ordered rules and seeded serial selection. [Managed import](configuration-lifecycle.md) uses the same validator and preserves unrelated active random streams. Check TestDefaultsAndActivation, TestValidation, TestAPIImportExportValidateAndRollback and TestManagedActivationStreamAndRestart.

[Target allowlists and suites](resilience-testing.md) use independent version 1 documents. Preserve fixed target IDs, ordered cases and steps, explicit verified and application-only intents, and legacy behavior for omitted intent. Explicit null or empty intent is invalid. Check TestTargetAndJSONAssertionValidation, TestCaseIntentValidation and TestExplicitCaseIntentCannotBecomeImplicitLegacy.

## Management v1

[OpenAPI](openapi.json) enumerates 48 operations on 35 paths. Its document version 1.2.0 is separate from the /api/v1 route prefix, suite version and SQLite schema. This matrix groups the operations under their normal contract tests. All privileged routes retain peer, Host, credential and browser-origin checks.

| Operations relative to /api/v1 | Required behavior | Owner and executable evidence |
|---|---|---|
| GET health, status, version, metrics and events | Authenticated envelopes, redaction and bounded paging. | Management · TestOpenAPIContract, TestAPISecurity |
| GET and POST services and scenarios, GET/PUT/DELETE by ID, POST activate and deactivate | Strong catalog ETag. Missing, malformed and stale write preconditions return 428, 400 and 412. Conflicts return 409. No rejected mutation becomes visible. | Management · TestOpenAPIContract, TestAPIResourceLifecycle |
| GET config, revisions and export, POST validate and import | Authenticated YAML, validation without a write, same-revision idempotence and rollback on failure. | Management and storage · TestOpenAPIContract, TestAPIImportExportValidateAndRollback |
| POST browser/bootstrap, POST and DELETE browser/session | One-time exchange, expiry, revocation and same-origin restrictions. | Management · TestBrowserOpenAPIContract, TestBrowserSessionLifecycle, TestBrowserSameOriginAndCSRFPolicy |
| GET events/stream | [SSE](event-stream.md) cursor resumes after the prior ID. Distinguish overwrite gaps from process resets. Enforce capacity and disconnect cleanup. | Management · TestStreamReplayGapAndRestart, TestStreamAuthCapacityAndCleanup, TestStreamHTTPFramingAndShutdown |
| GET test-targets, POST test-definitions/validate and import, GET/POST test-suites and tests, GET/PUT/DELETE by ID, GET suite export | Suite ETags are independent of catalog revisions. Stale replacement fails. Preserve test order and saved definitions. | Management and resilience · TestOpenAPIResilience |
| POST suite or case run and run cancellation, GET test-runs, individual run, report, report/junit and traffic lookup | Revision-checked admission, retained history, per-case claims, report readiness and unavailable traffic after restart or overwrite. | Management and resilience · TestOpenAPIResilience, TestCLIManagedRunAndRetainedReport |

## Evidence, exits and persistence

- **CLI.** The [eight exit numbers](cli.md#exit-status) are 0 success, 1 failed assertion, 2 invalid input, 3 inconclusive evidence, 4 execution or output error, 5 unconfirmed cleanup, 124 deadline and 130 cancellation. TestCLIExitAndJUnit pins the result mappings. TestCLIHelpValidationAndInitialization pins invalid input. A cancelled durable run can accompany exit 124. A changed management process after acknowledged admission can leave cleanup unconfirmed. Never rerun automatically.
- **Resilience.** Check intent and state together for each case. Missing attribution, overflow and pending work can prevent proof. Reducing stored samples alone preserves the evaluation. A failed application assertion outweighs an inconclusive fault. [Recovery in version 1](resilience-testing.md#what-recovered-proves) can pass on a forwarded 404. TestVerifiedIntentExecution, TestCLIStandalone and the [recipe controls](checkpoint-e4-report.md) cover these distinctions.
- **Reports.** [JSON](reports.md) is the engine record. It has no separate report-format version. Preserve missing historical fields, case and assertion order, durations, diagnostics, counts and cleanup. JUnit projects assertions and lifecycle errors. A process teardown error can add an XML cleanup failure while the JSON still reflects the engine. Check TestCLIExitAndJUnit, TestRunReportSizeBoundary and upgrade.py.
- **Storage.** [Schema 2](persistence.md) accepts fresh databases and transactional upgrades from schema 1. Reject future, foreign or damaged inputs. Preserve committed state, immutable retained reports and monotonic IDs across restart. TestMigrationTwoRollbackAndRetry, TestUpgradeVersionOneAndRecoverAbandonedRun, TestRejectForeignDatabaseAndFutureSchema and TestStorageRecoveryAfterProcessExit cover distinct failure points.
- **Restore.** [Earlier preview rehearsals](release-publication-v0.4.0.md) covered v0.1.0, v0.1.1, v0.2.0 and v0.3.0 on macOS arm64. The [B1 rehearsal](verification.md#b1-contract-comparisons) adds v0.4.0 as a source. Stop first, copy the database and remaining sidecars together, protect credentials separately, and test a working copy. Roll back using the original executable and a separate untouched backup. YAML export omits run history. Opening upgraded data with an older executable is unsupported.
