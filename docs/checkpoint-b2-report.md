# B2 local qualification report · beta blocked

18 December 2026 · Branch `frank/b2-reliability-security` · [B1 baseline](https://github.com/fdasabino/stresswire/commit/1ba1ab4d7cb4a294ceb9fa30d459d240e48c56cc) · [Run instructions](../tests/qualification/README.md) · [Security review](b2-security-review.md)

**Keep B2 open.** No dedicated Linux amd64 machine or self-hosted runner was available. No chargeable resource was provisioned. The ARM pilot and targeted rehearsals validate the tooling locally. The native pilot, targeted qualification on that host, build freeze, uninterrupted 24-hour release and companion runs and their reconciliation remain outstanding. No production code, dependencies, APIs, SQLite schemas, configuration contracts or assertion semantics changed.

## Exact rehearsal inputs

| Input | Recorded value |
| --- | --- |
| Tested commit | `d541ac2a17af4fccc04907d5757148ef0ff44d00`, clean, Go 1.27.5, CGO disabled, trimpath |
| Linux arm64 Stresswire SHA-256 | `edbafbc41b7028cd7a9f2a193fd27d943a537c10088e51b75a8fa71f6bcdf9fc` |
| Synthetic application SHA-256 | `13d887f8284d9e86bd07bc860cb693af75de94242ff370a55f1f8beaf8be2473` |
| Test companion SHA-256 | `10e464e460c8d488ed30d5aae6f69e41ac06bb9039331f7c8277257dbea651b7` |
| Environment | Apple M5, Darwin 27.3.0, Docker 29.10.2, Linux 7.0.14-linuxkit aarch64, Python 3.13.18, overlayfs, monotonic clock |
| Isolation | No external container network, dropped capabilities, 2 GiB and 256 process limit per container, four CPU quota, CPUs 6–9 for the pilot and 2–5 for a concurrent five-minute companion check, descriptor limit 1,048,576. The underlying Mac remained shared. |
| Local image ID | `sha256:f0fa218d5b06f9b9235024fa061cde2cb141f726de52134471053d2d9b5324a3` |
| Linux amd64 | Cross-build succeeded. The unexecuted command digest was `3676849ff38963b315c9eef00b3cf95071bee7b6da072bb9535a180aec6f2cbd`. A native qualification build still needs its own recorded digest. |

## Calibration and independent accounting

The final complete pilot used 16 reusable HTTP/1.1 clients, seed 42, seven response classes, managed request logs disabled, one private outage case and one unrelated edit per minute. All 30 cases passed including explicit application content checks. Revisions advanced from 1 to 31. The negative controls ran before accounting. Wrong status exited 1 and missing context exited 3. A passing v1 recovery assertion alone still permits a forwarded 404.

| Phase | Live starts | Private calls | Total | Forwarded | Injected | Upstream errors | Cancelled |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 25 minutes at 100/s | 150,000 | 75 | 150,075 | 120,050 | 37,525 | 37,500 | 0 |
| 5 minutes at 200/s | 60,000 | 15 | 60,015 | 48,010 | 15,005 | 15,000 | 0 |
| Combined | 210,000 | 90 | 210,090 | 168,060 | 52,530 | 52,500 | 0 |

The provider independently received 105,000 ordinary calls, 52,500 genuine failures, 10,500 latency injections and 60 private calls. Both slot digests agreed with the schedule. The four short-circuit fault types each produced 10,500 responses without dispatch. Private activation added 30 injections. Every scheduled minute met its start count. There were 27 and 77 starts at least one period late respectively. No missing slots, duplicate dispatches, unexplained outcomes or cancelled calls were observed.

Three stream readers received all 210,210 events after their starting cursor. The slow reader received 195,069 events with 15,141 explicitly signaled missing IDs and two reconnects. All four ended at sequence 210,222 from sequence 12. The final backlog drained in 0.121 seconds. The five-minute companion replayed the same 200/s schedule separately and reconciled 60,015 calls. Its final drain took 0.123 seconds.

## Resource observations

These are pilot samples taken once per minute. The first minute includes startup effects. Neither phase supplies a steady-hour comparison. Latency is elapsed time from the scheduled send through response validation across the local synthetic fixture, including the proxy and provider.

| Measure | 100/s | 200/s |
| --- | ---: | ---: |
| RSS, first to last sample | 18.49 to 24.40 MiB | 24.27 to 24.66 MiB |
| Median descriptors | 37 | 41 |
| Median CPU seconds per 1,000 proxy calls | 0.630 | 0.534 |
| Peak minute CPU share of four CPUs | 1.72% | 2.82% |
| Ordinary p50 / p95 / p99, ms | 42.690 / 44.750 / 44.942 | 41.998 / 43.196 / 44.074 |
| Provider failure p95, ms | 44.726 | 43.199 |
| Injected delay p95, ms | 64.854 | 64.089 |
| Scheduler lag p95, ms | 2.124 | 1.013 |

RSS rose early and stayed near 24 MiB from minute seven onward. Two listeners were present in every sample. The main database reached 331,776 bytes. WAL peaked at 1,095,952 bytes. The reuse target permits transient growth. The separate five-minute companion peaked at 2,523,320 live heap bytes and 73 goroutines. The approved 20% and five-count growth limits and six-hour trend review remain unscored.

## Targeted evidence and decisions

| Gate | Local result | Qualification decision |
| --- | --- | --- |
| Capacity | Ten rounds each at 128 handlers, 16 short API requests, four streams and one run. Excess requests and conflicting admissions were rejected. Stale writes failed. All 40 checks recovered in 0.312–0.330 seconds. Each replay accounted for 76 overwritten IDs and 1,024 retained events. | Pass locally. Repeat on the qualifying host. |
| Interruption | Ten repetitions each of cancellation during latency and after dispatch, deadline, graceful stop, forced exit, discarded admission body and failed terminal persistence. All 70 stopped copies passed integrity checks. Each trial rejected the prior capability after restart and admitted another run within 0.020 seconds of the fixture's readiness check. | Pass locally. The admission fixture discards the body after the headers. Separate CLI tests cover ambiguous responses. |
| Crash boundaries | Forty race-enabled child exits with 16 in-flight forwards, covering uncommitted changes, commit before publication, queued and running rows. Restart restored the durable revision and reconciled abandoned work. | Pass locally. The child uses explicit persistence boundaries to avoid timing a process kill. |
| Storage | Definition requests at 32 KiB ±1 byte, exact 256 KiB report controls, compaction, 256 revisions and 64 retained suite revisions and runs. Retained reports stayed byte-identical across reopen and refused updates. SQLite accepted 12,288 pages and refused 12,289. An isolated 8 MiB tmpfs exhausted its quota, rejected a write at revision 2 and later accepted revision 3. | Pass locally. No operating-system volume was exhausted. |
| Security | 37 focused race-enabled checks passed. Current Go and npm scans returned zero known vulnerabilities in scope. No new critical, high or confirmed trust-boundary issue was identified. | Local checks passed. Repeat for the frozen inputs and review residual risks. |
| Sustained correctness, resources and cleanup | No qualifying 24-hour run. The two full-duration evidence sets, exact 8,644,320-request reconciliation and resource comparisons are missing. | **Blocks beta.** No qualification freeze, merge or release. |

## Repository checks

Local `make verify`, `make vuln`, `CGO_ENABLED=0 make smoke-managed smoke-resilience smoke-cli` and `make workload benchmark` each exited 0. The managed smoke recorded three requests, two forwards, one injection, one genuine upstream error and zero cancellations. The resilience smoke paired a passing case with a deliberate assertion failure. The separate recipe checks reproduced the expected CLI exits twice each. Five offline tests exercised the measurement controls.

On the Apple M5, macOS arm64, Go 1.27.5, GOMAXPROCS 10, both 16-worker integration workloads recorded 10,000 requests, 9,221 forwards, 779 injected responses, 2,500 genuine upstream errors and zero cancellations. The managed run added ten edits and reconciled 8,986 overwrites among 10,010 events. Three one-second forwarding benchmark samples ranged from 60,048 to 61,441 ns/op, 13,470 to 13,478 B/op and 153 allocations/op. These measurements are separate from the Linux pilot.

## Failed attempts and disposition

1. The initial fixture used the same authority for application and dependency. HTTP 422 correctly refused import. Separate loopback listeners fixed the fixture. The first smoke also found a duplicate final resource sample, corrected before calibration.
2. The first headroom attempt reconciled traffic but left a deliberately throttled reader behind during drain. The harness now stops throttling only when traffic ends. It still checks every cursor transition and the original ten-second deadline. The complete pilot and companion reruns passed.
3. Two overlapping development runs encountered the same 549-second host idle sleep and hit their bounded queues. Both were discarded. New runs used process-scoped idle sleep prevention and fresh state. No intervals were spliced. Neither a queue limit nor a scoring threshold was changed.

B3, E3, D4 and Finton integration remain deferred. The next step is a reserved, isolated native host, followed by the [qualification sequence](../tests/qualification/README.md) and review of both complete evidence sets.
