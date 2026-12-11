package integration

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"runtime/metrics"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The profile is an explicit opt-in measurement on a synthetic test process.
// It adds no profiling surface to the Stresswire executable.
func TestManagedResourceProfile(t *testing.T) {
	if os.Getenv("STRESSWIRE_RESOURCE_PROFILE") != "1" {
		t.Skip("set STRESSWIRE_RESOURCE_PROFILE=1 to measure a local synthetic process")
	}
	cpu := func() float64 {
		samples := []metrics.Sample{{Name: "/cpu/classes/total:cpu-seconds"}, {Name: "/cpu/classes/idle:cpu-seconds"}}
		metrics.Read(samples)
		return samples[0].Value.Float64() - samples[1].Value.Float64()
	}
	db := privateDatabase(t)
	snapshot := func(stage string) {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		var total int64
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if file, err := os.Stat(db + suffix); err == nil {
				total += file.Size()
			}
		}
		fds := "unavailable"
		for _, path := range []string{"/proc/self/fd", "/dev/fd"} {
			if entries, err := os.ReadDir(path); err == nil {
				fds = fmt.Sprint(len(entries))
				break
			}
		}
		t.Logf("%s heap_live=%d heap_system=%d goroutines=%d visible_fds=%s sqlite_bytes=%d", stage, m.HeapAlloc, m.HeapSys, runtime.NumGoroutine(), fds, total)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "synthetic resource body")
	}))
	defer upstream.Close()
	start := time.Now()
	fixture := startManaged(t, db, fmt.Sprintf("services: [{name: demo, route: /sample, upstream: %q}]", upstream.URL), nil)
	t.Logf("managed in-process start=%s", time.Since(start))
	runtime.GC()
	snapshot("idle")
	before := cpu()
	time.Sleep(time.Second)
	runtime.GC()
	t.Logf("idle measurement elapsed≈1s non-idle Go runtime CPU≈%.3fs (includes sampling GC)", cpu()-before)
	req := request(t, "GET", fixture.management.URL+"/api/v1/events/stream", nil)
	req.Header.Set("Authorization", "Bearer "+managementTestToken)
	stream, err := fixture.management.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != 200 {
		t.Fatal(stream.Status)
	}
	lines := bufio.NewScanner(stream.Body)
	for lines.Scan() && lines.Text() != "event: ready" {
	}
	if err := lines.Err(); err != nil || lines.Text() != "event: ready" {
		t.Fatalf("stream never reached readiness: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for lines.Scan() {
		}
	}()
	snapshot("idle with active SSE subscriber")
	until := time.Now().Add(2 * time.Second)
	var group sync.WaitGroup
	var forwarded atomic.Uint64
	client := fixture.proxy.Client()
	client.Transport.(*http.Transport).MaxIdleConnsPerHost = 16
	for range 16 {
		group.Go(func() {
			for time.Now().Before(until) {
				res, err := client.Get(fixture.proxy.URL + "/sample")
				if err != nil {
					t.Error(err)
					return
				}
				size, err := io.Copy(io.Discard, res.Body)
				res.Body.Close()
				if err != nil || res.StatusCode != 200 || size != int64(len("synthetic resource body")) {
					t.Errorf("unexpected resource profile response: %s bytes=%d error=%v", res.Status, size, err)
					return
				}
				forwarded.Add(1)
			}
		})
	}
	time.Sleep(time.Second)
	snapshot("sustained traffic with SSE subscriber")
	group.Wait()
	t.Logf("asserted forwarded responses=%d", forwarded.Load())
	stream.Body.Close()
	<-done
	start = time.Now()
	fixture.stop()
	t.Logf("managed in-process stop after draining traffic=%s", time.Since(start))
	snapshot("after shutdown")
}
