# B2 production qualification

The [controlled beta decision](../../docs/checkpoint-b2-report.md) leaves this sequence mandatory before production. The two-hour ARM rehearsal is separate evidence. Retain all original workload, duration, integrity and resource limits below.

Run from the repository root. This is a private synthetic test harness. It adds no release endpoints, migrations or runtime flags. Keep the evidence outside version control. Test-only runs on an ARM host can validate instrumentation. They cannot qualify the approved Linux amd64 workload.

## Reserve and identify the host

Reserve a dedicated native Linux amd64 machine and an uninterrupted window of at least 30 hours plus the time for the targeted checks. Use two disjoint four-CPU sets for release and companion when running together, with at least 2 GiB available to each container plus system overhead. Otherwise book another full window. Disable suspension, unattended restarts and competing work during collection. Use local storage for SQLite. Reserve up to 2 GiB per evidence set separately. The quota fixture only fills a private 8 MiB tmpfs.

Use an existing local Docker engine with cgroup v2, the Go toolchain specified by go.mod, Python 3.13 and a locally available, reviewed Python 3.13 Linux image with stat. Set B2_IMAGE to its immutable local sha256 image ID and record its registry digest separately. Set B2_CPUS to the reserved processor list. No image is pulled by the launcher. Use four new loopback-only ports in the isolated container for the proxy, management, synthetic provider and application. The example also binds a spare loopback bank listener.

Start with a clean checkout. Build once. Keep the revision and checksums outside the source tree. Record the host identity, CPU model, power policy, disk type and reservation in the private evidence directory.

```sh
set -eu
umask 077
test -z "$(git status --porcelain)"
export B2_BIN="$PWD/dist/b2/bin-$(git rev-parse --short HEAD)"
mkdir -p "$B2_BIN"
export CGO_ENABLED=0
go build -trimpath -o "$B2_BIN/stresswire" ./cmd/stresswire
go build -trimpath -o "$B2_BIN/example" ./examples/resilience
go test -c -trimpath -o "$B2_BIN/companion" ./cmd/stresswire
git rev-parse HEAD > "$B2_BIN/revision"
(cd "$B2_BIN" && sha256sum stresswire example companion > SHA256SUMS)
"$B2_BIN/stresswire" version --json
go version -m "$B2_BIN/stresswire"
unset CGO_ENABLED
```

Check the output for the expected revision, unmodified tree and native platform. Retain all three digests. The sampler uses the normal CLI from a Linux test executable with a separate signal handler. Its results describe a different process. It never forces a GC or listens for a profiling connection.

## 1. Validate measurements and calibrate

```sh
python3 -B -m unittest discover -s tests/qualification/checks -v
sh tests/qualification/launch.sh smoke preflight
sh tests/qualification/launch.sh smoke sampling companion
sh tests/qualification/launch.sh pilot pilot
```

Use a new directory name for every attempt. Inspect dist/b2/NAME/check.log during the run. The pilot has 25 minutes at 100 requests per second and five minutes at 200. It requires the deliberately wrong outcome to exit 1 and missing context to exit 3. Require both phase ledgers, all 30 resource samples, all latency histograms, four reconciled readers, integrity and listener cleanup. A slow reader pauses for 350 ms per 50 events during traffic. It consumes buffered frames at normal speed during final drain. The ten-second drain deadline is measured from the scheduled end, including time spent collecting the final counters.

## 2. Targeted gates

```sh
sh tests/qualification/launch.sh capacity capacity
sh tests/qualification/launch.sh interrupt interrupt
sh tests/qualification/launch.sh quota quota
go test -race -v -count=10 -timeout 120s -run '^TestStorageRecoveryAfterProcessExit$' ./internal/storage
STRESSWIRE_PAGE_BUDGET=1 go test -race -v -count=1 ./internal/storage
go test -race -v -count=10 -timeout 120s -run '^Test(SlowStreamDoesNotBlockPublisher|VerifiedIntentExecution|ManagedActivationStreamAndRestart)$' ./internal/management ./internal/resilience ./tests/integration
make verify
CGO_ENABLED=0 make smoke-managed smoke-resilience smoke-cli
go mod verify
go mod tidy -diff
make vuln
npm --prefix web audit --audit-level=low
npm --prefix tests/browser/compat audit --audit-level=low
```

Review the [security boundaries and dispositions](../../docs/b2-security-review.md) and the [B1 contract matrix](../../docs/compatibility.md). Preserve versions, scanner dates and exact exit statuses. Resolve every critical or high issue, trust violation, safety failure or unexplained result before sustained collection. Source changes affecting qualification invalidate the affected evidence. Preserve failed attempts separately and repeat the corresponding checks.

## 3. Freeze and measure

Confirm all prior gates, the host reservation, revision, approved budgets and checked binary hashes before the soak. A validated launcher invocation does not establish those prerequisites by itself. Use separate shells with disjoint CPU reservations, or run sequentially on the same isolated CPUs.

```sh
sh tests/qualification/launch.sh soak release-24h
sh tests/qualification/launch.sh soak companion-24h companion
```

The measured interval follows a separate 900-second warm-up with a drain and counter snapshot. Each measured minute schedules 6,000 calls over 16 reusable clients, runs one private outage test and commits one unrelated catalog edit. Order is shuffled per second with seed 42. A start delayed by one period is counted as late. A full client queue, a start outside its minute, omitted completion, timeout, disconnect or unexpected result invalidates the run. The ledger hashes a byte per scheduled slot at both generator and provider. Codes distinguish ordinary, upstream failure and delayed dispatch, with zero for synthetic non-dispatch. Private snapshot calls carry no live slot identifier and have separate fixture counts. No private capability may reach the provider.

| Measured interval | Requests | Forwards | Injections | Provider errors | Cancellations |
| --- | ---: | ---: | ---: | ---: | ---: |
| Live | 8,640,000 | 6,912,000 | 2,160,000 | 2,160,000 | 0 |
| Private | 4,320 | 2,880 | 1,440 | 0 | 0 |
| Total | 8,644,320 | 6,914,880 | 2,161,440 | 2,160,000 | 0 |

Latency injections also forward. HTTP 503 from the synthetic provider is independently distinguished from a locally injected 503. The outage recipe checks live 42, fallback 40 and live 42. The [v1 recovery meaning](../../docs/resilience-testing.md#what-recovered-proves) stays unchanged.

## 4. Review evidence

The launcher writes host.txt, manifest.json, numbered resource and microsecond histogram files, per-phase ledgers, streams.json and a completion marker. It runs assess.py to reconstruct p50, p95 and p99 using nearest ranks over combined histogram counts. An incomplete run has no valid completion record. Never splice interrupted runs. Keep sanitized JSON and logs only.

Compare first and last steady hours. Median RSS, live heap, CPU seconds per 1,000 calls and each class's p95 may grow at most 20%. Median descriptors and goroutines may rise by at most five each. Review any increasing trend in the last six hourly medians, scheduler backlog, temp files and WAL growth. Five consecutive minutes over 80% of assigned CPU, missing data, unexplained outcomes, failed cleanup or a growth limit breach block acceptance. A 1 MiB WAL reuse target permits transient growth. Require an orderly stop with reusable addresses within 15 seconds. Verify both processes, artifact identity and host OOM history independently before sign-off. The analyzer cannot authorize a merge, release or change of limits.
