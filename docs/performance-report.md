# Checkpoint F performance report

Checkpoint E at `852ea35` and the Checkpoint F working tree were measured on the same Apple M5, Darwin arm64, Go 1.27.5, with `GOMAXPROCS=10`. The E run used an archive of the tagged commit. Both runs used synthetic HTTP/1.1 endpoints on loopback. Diagnostics were disabled in forwarding benchmarks. Measurements characterize these fixtures.

## Method

The forwarding benchmark uses a reused `http.Transport`, a 15-byte upstream reply, up to 64 idle client connections per host, and 10 concurrent workers under `testing.B.RunParallel`. Event variants use a bounded 1,024-entry ring and zero, one or four authenticated SSE readers. Execute five 300 ms samples.

```sh
GOMAXPROCS=10 make benchmark BENCH_COUNT=5 BENCH_TIME=300ms
GOMAXPROCS=10 make workload WORKLOAD_COUNT=5
GOMAXPROCS=10 go test -run '^$' -bench '^BenchmarkProxyConcurrentStreams/subscribers=1$' \
  -benchtime=2s -memprofile memory.pprof -mutexprofile mutex.pprof \
  -blockprofile block.pprof ./tests/benchmarks
STRESSWIRE_RESOURCE_PROFILE=1 GOMAXPROCS=10 go test -count=1 -v \
  -run '^TestManagedResourceProfile$' ./tests/integration
```

The workload uses 16 workers with reusable HTTP connections, 10,000 requests per sample and application payloads of 8 to 20 bytes. Managed samples apply 10 catalog edits around active traffic. Each sample asserted 9,221 forwards, 779 injected responses, 2,500 genuine upstream errors and zero cancellations. The managed ring retained 1,024 of 10,010 events and accounted for 8,986 overwrites.

Medians and ranges summarize five samples without a test of statistical significance. The profiler measures separate instrumented runs. Allocation-space totals and cumulative mutex delay are sensitive to the number of requests completed during those runs.

## Workloads

| Fixture | E median throughput / range | F median throughput / range | E median p95 / range | F median p95 / range |
| --- | ---: | ---: | ---: | ---: |
| File mode | 39,740 / 38,548–40,820 req/s | 61,645 / 51,582–63,003 req/s | 669 / 658–682 µs | 571 / 559–663 µs |
| Managed mode | 44,283 / 42,145–45,183 req/s | 63,538 / 59,851–65,000 req/s | 685 / 660–727 µs | 546 / 542–596 µs |

| Benchmark | E ns/op median and range | F ns/op median and range | E → F B/op median | E → F allocs/op median |
| --- | ---: | ---: | ---: | ---: |
| Forwarding | 62,879 (62,760–63,303) | 60,181 (59,803–60,640) | 46,763 → 13,466 | 157 → 153 |
| Concurrent | 30,897 (30,718–33,418) | 18,444 (18,229–18,670) | 48,840 → 13,623 | 157 → 152 |
| Concurrent + one SSE | 23,597 (23,089–25,550) | 17,243 (17,054–17,657) | 46,998 → 13,481 | 156 → 152 |
| Concurrent + four SSE | 23,464 (23,226–25,293) | 17,226 (17,012–17,527) | 47,022 → 13,548 | 157 → 153 |

The E allocation profile attributed 3.15 GB of 4.60 GB sampled allocation space to `httputil.ReverseProxy.copyBuffer`. The F sample had no flat allocation attributed to that function. Request parsing and header cloning then accounted for a larger portion of the remaining allocation space. The profile parser was loaded from the checksum-pinned `github.com/google/pprof/profile` package in a temporary module. The Go 1.27 toolchain installed on this host does not ship `go tool pprof`.

The configured `httputil.ReverseProxy.BufferPool` has 32 KiB buffers and retains at most 64 idle buffers or the handler concurrency limit, whichever is smaller. Return clears the borrowed buffer before any reuse. Pool capacity bounds the additional idle memory at 2 MiB. Unit tests cover clearing, independent borrows and the idle bound. Integration coverage includes independently marked concurrent bodies over 128 KiB, streaming cancellation, graceful drain, and truncated upstream responses. [Go reverse proxy BufferPool](https://pkg.go.dev/net/http/httputil#BufferPool)

## Event delivery and logging

In the two-second one-subscriber mutex profiles, request insertion and page reads accumulated about 3.72 ms and 2.73 ms of sampled delay on E, and about 1.64 ms and 0.14 ms on F. Those paths were a small part of total sampled mutex delay, about 1.30 s on E and 0.62 s on F across goroutines. The ring releases its lock before network writes. Tests cover overflow, replay gaps, subscriber admission and slow consumers. The observed cost did not justify changing the ring design.

Median full-ring recording cost on F was 46.99 ns/op with logging disabled, 892.1 ns/op with JSON logging to a discard sink, and 2,490 ns/op to a regular local file written through the OS page cache. File writes did not call fsync per event. Synchronous logging remains optional. A blocked operator log sink can delay traffic and shutdown. An asynchronous queue would need a separate bounded-delivery and loss contract.

## Resource observations

The in-process resource fixture ran the managed proxy, a synthetic upstream and the test harness in the same process. It measured Go heap accounting rather than RSS. One subscriber increased the idle goroutine count from 6 to 11 and the visible descriptor count from 11 to 13. Descriptor enumeration can include the measurement descriptor.

| Measurement | E | F |
| --- | ---: | ---: |
| Startup to listeners available | 4.65 ms | 5.62 ms |
| Idle live Go heap | 1.44 MB | 1.44 MB |
| Non-idle Go runtime CPU over about 1 s idle, including sampling GC | 3 ms | 4 ms |
| Mid-traffic live heap with one SSE subscriber | 3.65 MB | 5.29 MB |
| Mid-traffic goroutines / visible descriptors | 133 / 77 | 133 / 77 |
| Asserted responses over the two-second load | 83,081 | 129,781 |
| SQLite footprint while running | 115,368 bytes | 115,368 bytes |
| Managed shutdown after traffic drained | 52.01 ms | 51.89 ms |
| Post-shutdown goroutines / visible descriptors | 3 / 7 | 3 / 7 |
| SQLite footprint after database close | 90,112 bytes | 90,112 bytes |

F sustained more requests in the fixed-duration interval. The heap samples include report-independent HTTP allocations and do not compare equal request counts. A standalone checkout command in E took 306 ms with approximately 23.4 MB peak RSS. A separate standalone F checkout sample reached readiness in 2.778 ms, finished in 162 ms and peaked at 23.3 MB RSS. The F onboarding passing and failing case proxies became ready in 6.213 ms and 5.518 ms. There is no separate attribution for browser-renderer memory, active resilience execution RSS versus CLI idle, or persistent disk growth under a long-running suite.
