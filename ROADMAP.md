# Stresswire roadmap

| Checkpoint | Scope | Acceptance criteria |
| --- | --- | --- |
| A · Proxy and fault engine | Executable, YAML, five faults, bounded telemetry, and local example | Build, formatting, vet, unit and integration tests, and race checks pass. The local example exercises forwarding and faults. The 10,000-request workload meets its assertions and the report records benchmark measurements and limitations. |
| B · Management API and persistence | Local management API, SQLite migrations, and validated runtime snapshots | Authenticated loopback CRUD and activation work without restart. SQLite recovery preserves the catalog. In-flight traffic retains its revision, stale edits fail, and event retention stays bounded. API contract, race checks, comparison workloads and the managed example pass. |
| C1 · Frontend integration | Same-origin browser sessions, embedded harness, bounded SSE and design handoff | Browser auth and SSE reconnect, gap, restart and slow-consumer tests pass. The contract, fixtures and measured subscriber costs are documented. |
| C2 · Graphical interface | Figma design and reviewed production React interface | Design is reviewed before implementation. The embedded application lets users manage scenarios and inspect live traffic using the C1 contract. |
| D · Advanced scenario execution and assertions | Scenario runs, sequencing, and assertions with machine-readable results | Test fixtures show retry and recovery assertions independently. Fixed inputs yield repeatable results under documented scheduling. Failed assertions are visible in a versioned report. |
| D2 · Resilience console | Saved test authoring, run progress, evidence, and report download | The console uses the existing APIs and verifies passing, failing, inconclusive and cancelled paths. |
| E · CLI, CI/CD and developer integrations | Scenario CLI, exit codes, and CI examples | A clean example project can run scenarios in CI and upload a report. Exit codes distinguish assertion failure from configuration and execution errors. |
| F · Security, performance and release preparation | Threat model review, performance budgets, packaging, and release automation | Profile measured hot paths, document verified browser and platform scope, and prepare local archives and an image. Hosted verification, native support, Docker runtime and licence confirmation gate unrestricted publication. |
| G · Public release | Release notes, docs, and supported distribution | Release artifacts and checksums are published with approval. A clean install completes the example on documented platforms. Licensing, contribution, and disclosure channels are available. |

## v0.2.0 resilience engine · Developer Preview

Milestone closed on 14 December 2026. The [publication record](docs/release-publication-v0.2.0.md) identifies the released revision, native verification and public asset digests.

| Work | Status | Evidence |
| --- | --- | --- |
| E1 · Verified outcomes | Complete | [Case intent and same-dependency recovery](docs/adr/0006-isolated-resilience-runs.md#e1-case-intent-and-compatibility) |
| E2 · Propagation diagnostics | Complete | [Step diagnostics and capture limits](docs/resilience-testing.md#dependency-diagnostics) |
| E3 | Deferred | Outside the approved v0.2.0 scope |
| E4 · Deterministic recipes | Complete | [Repeatability, three fault cases and three negative controls](docs/checkpoint-e4-report.md) |

## v0.3.0 console · Developer Preview

[Published on 17 December 2026](https://github.com/fdasabino/stresswire/releases/tag/v0.3.0) from `6369dd5b78d23cf2ef955545fac11450accb8ab0`.

| Work | Status | Evidence |
| --- | --- | --- |
| U1 · Product onboarding | Complete | [First-service journey](https://github.com/fdasabino/stresswire/pull/12) |
| U2 · Guided authoring | Complete | [Scenario and resilience test authoring](https://github.com/fdasabino/stresswire/pull/13) |
| U3 · Results and evidence | Complete | [Accepted results and visual review](https://github.com/fdasabino/stresswire/pull/14), [closure checks](docs/verification.md#results-and-evidence-browser-coverage) |
| U4 · Product refinement | Complete | [Design direction](docs/design-handoff/product-refinement.md), [acceptance report](docs/checkpoint-u4-report.md) |

### U4 refinement scope

- Strengthen the visual hierarchy of primary actions and supporting information.
- Make better use of available desktop space.
- Make mobile navigation more compact.
- Reduce the density of the assertion editor.
- Improve the typographic hierarchy of headings, labels and supporting text.
- Make progress through the workflow clearer.

## v0.4.0 developer adoption · Developer Preview

[Published on 17 December 2026](https://github.com/fdasabino/stresswire/releases/tag/v0.4.0) from `07bb59bbf24bd7123c69e961413388f474771938`. [Publication record](docs/release-publication-v0.4.0.md)

| Work | Status | Evidence and scope |
| --- | --- | --- |
| D1 · First local resilience experiment | Complete | [Implementation and closure](https://github.com/fdasabino/stresswire/pull/18), [demo commands](docs/cli.md#local-demo), [native verification](docs/platform-compatibility.md#d1-native-demo-verification) |
| D2 · Developer documentation and adoption | Complete | [PR #19](https://github.com/fdasabino/stresswire/pull/19), [native installation](docs/install.md), [first verified test](docs/first-resilience-test.md), [integration guides](docs/integration-recipes.md), [packaged CI](docs/ci-resilience.md) and [accepted revision check](https://github.com/fdasabino/stresswire/actions/runs/50045909914) |
| D3 · Developer Preview release preparation | Complete | [PR #21](https://github.com/fdasabino/stresswire/pull/21), [Package verification](docs/distribution.md#candidate-verification), [release gates](docs/release-readiness.md#publication-sequence) and [preview notes](docs/release-notes-v0.4.0.md). |

Five minutes is a first-use target. Automated native rehearsals exclude download and human interaction. Independent usability studies remain part of beta and release validation. E3, D4 and Finton integration remain deferred.

## v0.9.0 beta readiness · In progress

Feature development is frozen. No beta release is approved.

| Work | Status | Evidence and scope |
| --- | --- | --- |
| B1 · Contract stability | Complete | [PR #23](https://github.com/fdasabino/stresswire/pull/23), [acceptance report](docs/checkpoint-b1-report.md), [compatibility policy](docs/compatibility.md) and [upgrade and restore checks](docs/verification.md#b1-contract-comparisons). The v1 recovery predicate is unchanged. |
| B2 · Reliability and security | Accepted for controlled beta | [PR #24](https://github.com/fdasabino/stresswire/pull/24) · [Acceptance report](docs/checkpoint-b2-report.md). The two-hour Linux arm64 rehearsal on an M5 reconciled 720,360 requests. Use isolated, non-production environments. |
| B3 · Platform and accessibility validation | Proposal only | Review the five native targets, installation and security prompts, browser and responsive layouts, keyboard and assistive technology access, and independent onboarding. Execution requires approval. |

E3, D4 and Finton integration remain deferred.

## Production requirement · Open

Before production use, complete the [native Linux amd64 qualification](tests/qualification/README.md) on dedicated capacity. Freeze the build after calibration and targeted checks, then reconcile separate uninterrupted 24-hour release and companion runs. [Production acceptance criteria](docs/checkpoint-b2-report.md#production-requirement)
