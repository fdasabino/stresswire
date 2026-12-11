package integration

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stresswire/stresswire/internal/telemetry"
)

func TestSyntheticWorkload(t *testing.T) {
	const (
		requests = 10_000
		workers  = 16
	)
	var upstreamHits atomic.Uint64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		if r.URL.Path == "/upstream-error" {
			w.WriteHeader(502)
			_, _ = io.WriteString(w, "upstream")
			return
		}
		_, _ = io.WriteString(w, "forwarded")
	}))
	defer upstream.Close()
	f := newFixture(t, upstream.URL, "5s", `scenarios:
  - name: workload
    enabled: true
    service: synthetic
    seed: 42
    rules:
      - match: {method: GET, path: /probabilistic}
        fault: {type: http_error, status: 503, probability: 0.3}
`, nil)
	server := runFixture(t, f)
	client := server.Client()
	client.Timeout = 10 * time.Second

	latencies := make([]time.Duration, requests)
	var injected atomic.Uint64
	var firstError sync.Once
	var workloadErr error
	var group sync.WaitGroup
	start := time.Now()
	for worker := 0; worker < workers; worker++ {
		group.Go(func() {
			for i := worker; i < requests; i += workers {
				path, wantStatus, wantBody := "/success", 200, "forwarded"
				switch i % 4 {
				case 1:
					path = "/probabilistic"
				case 2:
					path, wantStatus, wantBody = "/upstream-error", 502, "upstream"
				}
				then := time.Now()
				res, err := client.Get(server.URL + "/sample" + path)
				if err != nil {
					firstError.Do(func() { workloadErr = fmt.Errorf("request %d: %w", i, err) })
					return
				}
				body, err := io.ReadAll(res.Body)
				closeErr := res.Body.Close()
				latencies[i] = time.Since(then)
				if path == "/probabilistic" && res.StatusCode == 503 {
					wantStatus, wantBody = 503, "Service Unavailable\n"
					injected.Add(1)
				}
				if err != nil || closeErr != nil || res.StatusCode != wantStatus || string(body) != wantBody {
					firstError.Do(func() {
						workloadErr = fmt.Errorf("request %d: got %d %q, want %d %q; read %v, close %v",
							i, res.StatusCode, body, wantStatus, wantBody, err, closeErr)
					})
					return
				}
			}
		})
	}
	group.Wait()
	elapsed := time.Since(start)
	if workloadErr != nil {
		t.Fatal(workloadErr)
	}
	// The fixed seed produces 779 hits in 2,500 eligible draws. Concurrency
	// can change request assignment but cannot change this aggregate.
	const expectedInjected = 779
	if injected.Load() != expectedInjected || upstreamHits.Load() != requests-expectedInjected {
		t.Fatalf("response accounting: injected=%d upstream=%d", injected.Load(), upstreamHits.Load())
	}
	want := telemetry.Counts{
		TotalRequests: requests, ForwardedRequests: requests - expectedInjected,
		InjectedFaults: expectedInjected, UpstreamErrors: requests / 4,
	}
	waitFor(t, "final workload counters", func() bool { return f.recorder.Counts() == want })
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	t.Logf("%s %s/%s GOMAXPROCS=%d workers=%d", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0), workers)
	t.Logf("counts=%+v elapsed=%s throughput=%.0f req/s p50=%s p95=%s p99=%s",
		want, elapsed.Round(time.Millisecond), requests/elapsed.Seconds(),
		latencies[requests*50/100-1].Round(time.Microsecond),
		latencies[requests*95/100-1].Round(time.Microsecond),
		latencies[requests*99/100-1].Round(time.Microsecond))
}
