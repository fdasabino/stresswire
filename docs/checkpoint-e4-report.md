# E4 local acceptance and v0.2.0 assessment

14 December 2026 · Local branch `feature/e4-deterministic-resilience-recipes` based on `9ca0680`.

## Milestone status

- **E1 merged.** [PR #8](https://github.com/fdasabino/stresswire/pull/8) established verified, application-only and legacy case semantics. [Main CI passed](https://github.com/fdasabino/stresswire/actions/runs/49115759695).
- **E2 merged.** [PR #9](https://github.com/fdasabino/stresswire/pull/9) took `67b8139` to `9ca0680` with identical source trees. [Branch CI](https://github.com/fdasabino/stresswire/actions/runs/49129201627), [PR CI](https://github.com/fdasabino/stresswire/actions/runs/49129225795), [resilience example](https://github.com/fdasabino/stresswire/actions/runs/49129225814) and [main CI](https://github.com/fdasabino/stresswire/actions/runs/49129721449) passed. Local review and regression tests confirmed that missing attribution leaves the cause open, complete forwarding can disprove a fault, and reduced samples remain distinct from capture gaps. Legacy records, sensitive-marker exclusion, 256 KiB compaction and irreducible report failure passed.
- **E4 passed locally.** [Recipes and controls](../examples/resilience/recipes/README.md) exercise the existing runner, CLI and evidence contracts. The engine, five fault types and runtime dependencies are unchanged. E3 remains deferred.

## Evidence

The [CLI check](../tests/cli/recipes.py) compared each case across two fresh application, bank and proxy processes with separate report directories. All twelve executions released the listener. Application and dependency results, diagnostic facts, JSON and JUnit assertions matched. Durations, IDs and timestamps were excluded. The combined positive suite also passed with 46 JUnit entries and zero failures or errors.

| Case | Both CLI exits | Result |
| --- | --- | --- |
| Outage | 0 | Verified. One bank 503, cached fallback and live recovery. |
| Deadline | 0 | Verified. One latency decision cancelled before dispatch, deadline fallback and live recovery. |
| Rate limit | 0 | Verified. One 429, seven-second retry hint parsed, cached fallback and live recovery. |
| Missing context | 3 | Inconclusive. Live response during private activation with zero attributed completions. |
| Wrong status | 1 | Failed. The application returned 200 against expected 503. Fault and recovery passed. |
| Absent fault | 1 | Failed. One complete bank forward disproved injection. Recovery remained inconclusive. |

## Local verification

Go 1.27.5 on darwin/arm64, Apple M5, GOMAXPROCS 10. All commands below exited 0.

- `make verify` covered formatting, vet, unit and integration tests, race checks, six fuzz targets and build. Cancellation, isolation, restart recovery and cleanup regressions passed.
- `go mod verify`, `go mod tidy -diff` and `make vuln` passed. The Go scan reported no findings.
- `CGO_ENABLED=0 make smoke-managed smoke-resilience smoke-cli` confirmed separate injected and upstream 503 events, managed recovery and the CLI results above. `python3 scripts/smoke-onboarding.py` verified fresh source installation and both example exits.
- `make web-verify smoke-browser` passed the contract, embedded build and Chrome 159 journeys including cancellation.
- `make workload` used 16 loopback workers. File and managed modes each recorded 10,000 requests, 9,221 forwards, 779 injected faults, 2,500 upstream errors and zero cancellations. Managed mode recorded 10 edits, 10,010 events and 8,986 overwrites.
- `make benchmark` completed three one-second samples per fixture, including serial and parallel proxy forwarding, one and four stream subscribers, rules, telemetry and managed updates. These samples support no comparative performance claim.

## Candidate plan

No material local regression was identified. This report records local acceptance before integration. See the [milestone status](../ROADMAP.md) and [Developer Preview notes](release-notes-v0.2.0.md) for the approved scope.

1. After approval to push E4, verify the PR workflows and post-merge CI. Record a clean, reviewed candidate SHA.
2. Run the existing [platform workflow](../.github/workflows/platforms.yml) with version `v0.2.0` at that SHA. Confirm Linux verification and browser jobs, all five native runs, archive checksums, SPDX and notices. Check the exact downloaded archives with the native onboarding tests.
3. Exercise the recipes and controls with the candidate binary through `STRESSWIRE_BINARY` and the CLI check. Confirm exit codes, reports and released listeners. Run container smoke if distributing an image.
4. Record the SHA, checksums, results and supported platforms. Obtain explicit approval before tagging or publishing. See [release readiness](release-readiness.md).
