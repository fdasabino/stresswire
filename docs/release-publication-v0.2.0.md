# Stresswire v0.2.0 · Developer Preview

[Published on GitHub](https://github.com/fdasabino/stresswire/releases/tag/v0.2.0) on 14 December 2026 at 11:16:43 UTC as prerelease 481520763. The v0.2.0 resilience engine milestone is closed. E1 verified outcomes, E2 propagation diagnostics and E4 deterministic recipes were accepted. E3 remains deferred.

## Provenance

- The public annotated tag `v0.2.0` (object `ad800195b6a0daf67575aebe0e0ca02d9475d381`) resolves to [`2163e74a58954e32cb9eb9a8f117db1cfef04fc7`](https://github.com/fdasabino/stresswire/commit/2163e74a58954e32cb9eb9a8f117db1cfef04fc7). Remote Git references and the GitHub commit lookup agreed.
- [Main CI](https://github.com/fdasabino/stresswire/actions/runs/49271550248) and [native verification](https://github.com/fdasabino/stresswire/actions/runs/49271571556) passed. The final workflow bundle SHA-256 was `ff8bd5fa0327b3e636eb4085c1454673a7ed41c00db47b12d850a3ee380bc602`. This identifies the workflow ZIP, separate from the six release files below.
- Published the original five hosted archives and their checksum file without rebuilding. No artifact from `9770362` was used. Historical tag targets and prior releases and their assets were preserved.

## Public download verification

Each public download matched its candidate bytes and GitHub asset digest. All five archives passed the downloaded checksum file. Each extracted executable matched its build record for binary SHA-256. All records specified v0.2.0, Go 1.27.5, the approved revision, a clean tree and the corresponding native target. The downloaded macOS arm64 executable also returned the expected metadata with `version --json`. Native execution on the five platforms was verified in the linked workflow.

| Release file | Bytes | SHA-256 |
| --- | ---: | --- |
| [SHA256SUMS](https://github.com/fdasabino/stresswire/releases/download/v0.2.0/SHA256SUMS) | 516 | `8debb6fda9ac3013b747d4beee34542c3dfbf1f890f29994a679b9713dde4c55` |
| [stresswire-v0.2.0-darwin-amd64.tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.2.0/stresswire-v0.2.0-darwin-amd64.tar.gz) | 11535108 | `47bd43486c2b5cad13c3e02e9e99b822aba239c9492affff1091aabf5362a94f` |
| [stresswire-v0.2.0-darwin-arm64.tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.2.0/stresswire-v0.2.0-darwin-arm64.tar.gz) | 10929073 | `fc985ff9df04f1380dd144edea3bbeea388844d088ce9299a222646e6aee96c3` |
| [stresswire-v0.2.0-linux-amd64.tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.2.0/stresswire-v0.2.0-linux-amd64.tar.gz) | 11499949 | `4967f96bb356a095724afc762d4b2d207bec218fe68a96f6a7f4b763207062f0` |
| [stresswire-v0.2.0-linux-arm64.tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.2.0/stresswire-v0.2.0-linux-arm64.tar.gz) | 10654919 | `16f65ecbfb208eec9b2dbf22636da89f732933fe8a6a4494c1fabe35ea4aeb84` |
| [stresswire-v0.2.0-windows-amd64.zip](https://github.com/fdasabino/stresswire/releases/download/v0.2.0/stresswire-v0.2.0-windows-amd64.zip) | 11659740 | `fa868e620943566402c5bbe1684c229aa5582696b8b472818757afe32f4b65dd` |

## Evidence boundary

The synthetic banking recipes demonstrate HTTP 503 fallback, deadline handling and HTTP 429 fallback with Retry-After parsing, followed by recovery. Attributed counts do not establish retry identity, order, scheduling or backoff timing. Application-only passes cover the application's checks. Legacy suites retain their original semantics. See the [tagged release notes](https://github.com/fdasabino/stresswire/blob/v0.2.0/docs/release-notes-v0.2.0.md).

## Verification carried forward from the reviewed revision

The candidate checks on the same clean revision returned exit 0 for `make verify`, `make vuln`, `make workload` and `make benchmark`. Both 16-worker workloads recorded 10,000 calls, 9,221 forwards, 779 injected faults, 2,500 upstream errors and zero cancellations each. The benchmark environment was Apple M5, macOS arm64, Go 1.27.5, GOMAXPROCS 10, with three one-second samples. Publication reused these results.

- `make smoke-managed` observed 401 without authorization, 200 before activation, injected and genuine 503s, then 200 after deactivation.
- `make smoke-resilience` passed the fallback and recovery case and detected the deliberately incorrect application contract.
- Candidate recipe executions returned exit 0 for all three positive cases, 3 for missing attribution and 1 each for the observed application failure and absent fault. JSON and JUnit agreed.
