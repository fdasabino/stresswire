# B1 contract stability

18 December 2026 · [PR #23](https://github.com/fdasabino/stresswire/pull/23) · [Baseline 098e28e](https://github.com/fdasabino/stresswire/commit/098e28e18b14927b560f8d8572c910b36b80c82e) · [Upgrade rehearsal 78c677f](https://github.com/fdasabino/stresswire/commit/78c677fb69e0105d2b169f5ceee9599e6de36d61)

## What a verified pass establishes

The published v0.4.0 executable and clean baseline agreed before edits. The B1 build reproduced the same results. In each standalone `stresswire test` run, the synthetic application returned 200. The proxy forwarded the baseline call, injected a 503 without dispatch and forwarded the final call to the same dependency. The fixture recorded exactly two calls. JSON and JUnit agreed and cleanup completed.

| Final upstream response | Final application checks | v1 recovered | Case and CLI exit |
|---|---|---|---|
| 200, 302, 404, 429 or 499 | Status 200 | Passed | Passed, 0 |
| 500 or 503 | Status 200 | Inconclusive | Inconclusive, 3 |
| 404 | Status 200, live mode and balance 42 | Passed | Failed, 1. The application returned cached data and balance 40. |

The [v1 predicate](resilience-testing.md#what-recovered-proves) establishes restored communication under the configured checks. Inspect the upstream status for HTTP success and assert application behavior explicitly. The console and examples now explain this distinction. The engine, CLI exits, OpenAPI document, stored formats and dependency versions are unchanged. The [compatibility policy](compatibility.md#change-policy) protects published inputs through at least one subsequent published minor release after notice, with narrow critical security and data-integrity exceptions.

## Upgrade and restoration

- The [native Windows amd64 job](https://github.com/fdasabino/stresswire/actions/runs/50273035090/job/155059946170) verified the v0.4.0 archive and executable digests. The same [rehearsal](verification.md#b1-contract-comparisons) passed locally on macOS arm64 and in an isolated Linux arm64 container.
- Three suites and four historical runs survived. Both clients agreed on passed, failed and inconclusive verified runs and a passing run with verified, application-only and legacy cases. A stale write was rejected. Revision 3 and a fifth run survived restart. Restoring the untouched stopped backup with the original executable returned the original history. Backup hashes matched.
- SQLite integrity, foreign keys, application ID and schema 2 passed on the original, after upgrade, after restart and after restore. The v0.4.0 database already used schema 2. Separate storage tests verified schema 1 migration, rollback after an injected abort, retry and recovery of abandoned work.
- NTFS checks covered the private directory, database, WAL and token at all four stages. Observed grants were limited to administrators, owner rights and SYSTEM. Operators must still choose a private parent. Application, dependency, proxy and management listeners closed and the temporary workspace was removed.
- [Earlier preview upgrades](release-publication-v0.4.0.md) remain macOS arm64 evidence. B1 does not establish arbitrary cross-version operation or in-place downgrade support.

## Verification

The [contract matrix](compatibility.md) maps commands, inputs, 48 API operations, reports, evidence and all eight CLI exits to checks. Local `make verify`, `make vuln`, `make web-verify`, CLI and browser smoke checks, desktop and compact authoring journeys and workflow lint exited 0.

The [first hosted asset comparison](https://github.com/fdasabino/stresswire/actions/runs/50273066865/job/155060052806) caught a stale downloadable guide. Rebuilding the embedded console brought the downloaded Markdown into exact agreement with the source. The rest of the JavaScript was byte-identical. See the [final PR checks](https://github.com/fdasabino/stresswire/pull/23/checks) for the updated bundle, native rehearsal and resilience example.

The proxy path is unchanged. Baseline `make workload benchmark` exited 0 on Apple M5, macOS arm64, Go 1.27.5, GOMAXPROCS 10. Each 16-worker workload recorded 10,000 requests, 9,221 forwards including 2,500 upstream errors, 779 injected faults and zero cancellations. The managed run added ten edits and overwrote 8,986 of 10,010 events. These short runs establish no sustained-load guarantee.
