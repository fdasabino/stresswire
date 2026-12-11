# Stresswire roadmap

| Checkpoint | Scope | Acceptance criteria |
| --- | --- | --- |
| A · Proxy and fault engine | Executable, YAML, five faults, bounded telemetry, and local example | Build, formatting, vet, unit and integration tests, and race checks pass. The local example exercises forwarding and faults. The 10,000-request workload meets its assertions and the report records benchmark measurements and limitations. |
| B · Management API and persistence | Local management API, SQLite migrations, and validated runtime snapshots | Authenticated loopback CRUD and activation work without restart. SQLite recovery preserves the catalog. In-flight traffic retains its revision, stale edits fail, and event retention stays bounded. API contract, race checks, comparison workloads and the managed example pass. |
| C · Web interface and live traffic | Embedded React UI and bounded SSE | A user configures scenarios and can distinguish injected failures from upstream failures in live traffic. SSE reconnect and slow-consumer tests pass. A build serves the UI from one executable. |
| D · Advanced scenario execution and assertions | Scenario runs, sequencing, and assertions with machine-readable results | Test fixtures show retry and recovery assertions independently. Fixed inputs yield repeatable results under documented scheduling. Failed assertions are visible in a versioned report. |
| E · CLI, CI/CD and developer integrations | Scenario CLI, exit codes, and CI examples | A clean example project can run scenarios in CI and upload a report. Exit codes distinguish assertion failure from configuration and execution errors. |
| F · Security, performance and release preparation | Threat model review, performance budgets, packaging, and release automation | Security findings are tracked with dispositions. Performance data is reproducible and reviewed. Standalone executable and Docker packaging pass smoke tests. |
| G · Public release | Release notes, docs, and supported distribution | Release artifacts and checksums are published with approval. A clean install completes the example on documented platforms. Licensing, contribution, and disclosure channels are available. |
