package integration

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/telemetry"
)

func TestSyntheticWorkload(t *testing.T) {
	runSyntheticWorkload(t, false)
}

func TestManagedSyntheticWorkload(t *testing.T) {
	runSyntheticWorkload(t, true)
}

func runSyntheticWorkload(t *testing.T, managed bool) {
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
	scenarios := `scenarios:
  - name: workload
    enabled: true
    service: synthetic
    seed: 42
    rules:
      - match: {method: GET, path: /probabilistic}
        fault: {type: http_error, status: 503, probability: 0.3}
`
	var server *httptest.Server
	var recorder *telemetry.Recorder
	var controller *managedFixture
	if managed {
		yaml := fmt.Sprintf("services: [{name: synthetic, route: /sample, upstream: %q, timeout: 5s}, {name: other, route: /other, upstream: %q}]\n", upstream.URL, upstream.URL)
		f := startManaged(t, privateDatabase(t), yaml+scenarios, nil)
		controller = &f
		server, recorder = f.proxy, f.recorder
	} else {
		f := newFixture(t, upstream.URL, "5s", scenarios, nil)
		server, recorder = runFixture(t, f), f.recorder
	}
	client := server.Client()
	client.Timeout = 10 * time.Second
	// Keep one reusable connection per worker. The default pool churns
	// through macOS ephemeral ports when this workload is repeated.
	client.Transport.(*http.Transport).MaxIdleConnsPerHost = workers

	latencies := make([]time.Duration, requests)
	var injected atomic.Uint64
	var firstError sync.Once
	var workloadErr error
	var group sync.WaitGroup
	var edits atomic.Int64
	var editDone chan error
	if controller != nil {
		editDone = make(chan error, 1)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		go func() {
			ticker := time.NewTicker(time.Millisecond)
			defer ticker.Stop()
			for i := 0; i < 10; i++ {
				for recorder.Counts().TotalRequests < uint64(100+20*i) {
					select {
					case <-ctx.Done():
						editDone <- ctx.Err()
						return
					case <-ticker.C:
					}
				}
				view, err := controller.control.Mutate(ctx, uint64(i+1), "service_updated", "other", func(doc *config.Document) error {
					doc.Services[1].Route = "/other-" + strconv.Itoa(i)
					return nil
				})
				if err != nil {
					editDone <- err
					return
				}
				if view.Revision.ID != uint64(i+2) {
					editDone <- fmt.Errorf("unexpected config revision %d", view.Revision.ID)
					return
				}
				if recorder.Counts().TotalRequests < requests {
					edits.Add(1)
				}
			}
			editDone <- nil
		}()
	}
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
	if editDone != nil {
		if err := <-editDone; err != nil {
			t.Fatal(err)
		}
		if edits.Load() == 0 {
			t.Fatal("none of the updates overlapped the traffic workload")
		}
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
	waitFor(t, "final workload counters", func() bool { return recorder.Counts() == want })
	if controller != nil {
		const expectedEvents = requests + 10
		waitFor(t, "final event retention", func() bool {
			return controller.recent.Read(0, 1).Latest == expectedEvents
		})
		events := controller.recent.Read(0, 1)
		if events.Dropped != expectedEvents-telemetry.EventCapacity {
			t.Fatalf("unexpected dropped count: %d", events.Dropped)
		}
		t.Logf("managed configuration edits during traffic=%d, events=%d, overwritten=%d", edits.Load(), events.Latest, events.Dropped)
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	t.Logf("%s %s/%s GOMAXPROCS=%d workers=%d", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0), workers)
	t.Logf("counts=%+v elapsed=%s throughput=%.0f req/s p50=%s p95=%s p99=%s",
		want, elapsed.Round(time.Millisecond), requests/elapsed.Seconds(),
		latencies[requests*50/100-1].Round(time.Microsecond),
		latencies[requests*95/100-1].Round(time.Microsecond),
		latencies[requests*99/100-1].Round(time.Microsecond))
}
