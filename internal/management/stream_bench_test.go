package management

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

// BenchmarkSyntheticProxyWithStreams isolates recording and SSE costs on the
// synthetic response path. SSE readers use net/http framing on in-memory pipes.
func BenchmarkSyntheticProxyWithStreams(b *testing.B) {
	cfg, err := config.Parse(strings.NewReader(`
services:
- {name: demo, route: /demo, upstream: 'http://localhost:9000'}
scenarios:
- name: forced
  service: demo
  enabled: true
  rules:
  - fault: {type: http_error, status: 503}
`))
	if err != nil {
		b.Fatal(err)
	}
	for _, subscribers := range []int{0, 1, 4} {
		b.Run(fmt.Sprintf("subscribers=%d", subscribers), func(b *testing.B) {
			recent := &telemetry.Recent{}
			record := telemetry.NewWithEvents(nil, recent)
			handler := proxy.New(cfg, record)
			defer handler.CloseIdleConnections()
			if subscribers > 0 {
				drainPipeStreams(b, recent, subscribers)
			}
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				req := httptest.NewRequest(http.MethodGet, "/demo/sample", nil)
				for pb.Next() {
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, req)
					if w.Code != http.StatusServiceUnavailable {
						b.Errorf("unexpected synthetic response %d", w.Code)
						return
					}
				}
			})
			b.StopTimer()
			counts := record.Counts()
			if counts.TotalRequests != uint64(b.N) || counts.InjectedFaults != uint64(b.N) {
				b.Fatalf("unexpected synthetic proxy counts %+v", counts)
			}
		})
	}
}

func drainPipeStreams(b *testing.B, recent *telemetry.Recent, subscribers int) {
	b.Helper()
	api := New(apiTestHost, apiTestToken, "", nil, nil, recent, nil)
	listener := &streamPipeListener{conn: make(chan net.Conn, subscribers), closed: make(chan struct{})}
	server := &http.Server{Handler: api}
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = server.Serve(listener)
	}()
	var readers sync.WaitGroup
	clients := make([]net.Conn, 0, subscribers)
	b.Cleanup(func() {
		api.StopStreams()
		for _, client := range clients {
			client.Close()
		}
		_ = server.Close()
		<-serveDone
		readers.Wait()
	})
	for range subscribers {
		client, pipe := net.Pipe()
		clients = append(clients, client)
		listener.conn <- streamPipe{pipe}
		if err := client.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
			b.Fatal(err)
		}
		request, err := http.NewRequest(http.MethodGet, "http://"+apiTestHost+streamPath, nil)
		if err != nil {
			b.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+apiTestToken)
		if err := request.Write(client); err != nil {
			b.Fatal(err)
		}
		response, err := http.ReadResponse(bufio.NewReader(client), request)
		if err != nil {
			b.Fatal(err)
		}
		if response.StatusCode != 200 {
			response.Body.Close()
			b.Fatalf("unexpected SSE status %d", response.StatusCode)
		}
		if err := client.SetDeadline(time.Time{}); err != nil {
			b.Fatal(err)
		}
		readers.Go(func() {
			defer response.Body.Close()
			_, _ = io.Copy(io.Discard, response.Body)
		})
	}
}
