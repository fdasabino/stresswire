package benchmarks

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/faults"
	"github.com/stresswire/stresswire/internal/proxy"
	"github.com/stresswire/stresswire/internal/rules"
	"github.com/stresswire/stresswire/internal/telemetry"
)

func BenchmarkProxyForwarding(b *testing.B) {
	benchmarkForwarding(b, false, false)
}

func BenchmarkProxyConcurrent(b *testing.B) {
	benchmarkForwarding(b, true, false)
}

func BenchmarkProxyForwardingEvents(b *testing.B) {
	benchmarkForwarding(b, false, true)
}

func BenchmarkProxyConcurrentEvents(b *testing.B) {
	benchmarkForwarding(b, true, true)
}

func benchmarkForwarding(b *testing.B, concurrent, events bool) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "synthetic reply")
	}))
	defer upstream.Close()
	cfg, err := config.Parse(strings.NewReader(fmt.Sprintf(`services:
  - name: synthetic
    route: /sample
    upstream: %q
`, upstream.URL)))
	if err != nil {
		b.Fatal(err)
	}
	var recent *telemetry.Recent
	if events {
		recent = &telemetry.Recent{}
	}
	h := proxy.New(cfg, telemetry.NewWithEvents(nil, recent))
	defer h.CloseIdleConnections()
	server := httptest.NewServer(h)
	defer server.Close()
	client := server.Client()
	client.Transport.(*http.Transport).MaxIdleConnsPerHost = 64
	target := server.URL + "/sample/example?kind=synthetic"

	send := func() bool {
		res, err := client.Get(target)
		if err != nil {
			b.Error(err)
			return false
		}
		bytes, readErr := io.Copy(io.Discard, res.Body)
		closeErr := res.Body.Close()
		if res.StatusCode != 200 || bytes != int64(len("synthetic reply")) || readErr != nil || closeErr != nil {
			b.Errorf("forwarding response: %d bytes=%d read=%v close=%v", res.StatusCode, bytes, readErr, closeErr)
			return false
		}
		return true
	}

	b.ResetTimer()
	if concurrent {
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				if !send() {
					return
				}
			}
		})
	} else {
		for range b.N {
			if !send() {
				break
			}
		}
	}
	b.StopTimer()
	if elapsed := b.Elapsed().Seconds(); elapsed > 0 {
		b.ReportMetric(float64(b.N)/elapsed, "req/s")
	}
}

func BenchmarkRuleEvaluation(b *testing.B) {
	configured := make([]rules.Rule, 0, 16)
	for i := range 16 {
		configured = append(configured, rules.Rule{
			Match: rules.Match{Method: "GET", Path: fmt.Sprintf("/resource/%d", i)},
			Fault: faults.Fault{Type: faults.HTTPError, Probability: 1},
		})
	}
	s := rules.NewScenario("rules", nil, configured)
	for b.Loop() {
		if _, ok := s.Select("GET", "/resource/15"); !ok {
			b.Fatal("last rule did not match")
		}
	}
}

func BenchmarkFaultSelection(b *testing.B) {
	seed := int64(42)
	s := rules.NewScenario("seeded", &seed, []rules.Rule{
		{Match: rules.Match{Method: "GET", Path: "/resource"}, Fault: faults.Fault{Type: faults.HTTPError, Probability: .3}},
	})
	for b.Loop() {
		if f, _ := s.Select("GET", "/resource"); f.Type != faults.HTTPError {
			b.Fatal("rule did not match")
		}
	}
}
