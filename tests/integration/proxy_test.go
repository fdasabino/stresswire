package integration

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

type fixture struct {
	handler  *proxy.Handler
	recorder *telemetry.Recorder
	cfg      config.Config
}

func newFixture(t *testing.T, upstream, timeout, scenarios string, logger *slog.Logger) fixture {
	t.Helper()
	return parseFixture(t, fmt.Sprintf(`services:
  - name: synthetic
    route: /sample
    upstream: %q
    timeout: %s
%s`, upstream, timeout, scenarios), logger)
}

func parseFixture(t *testing.T, yaml string, logger *slog.Logger) fixture {
	t.Helper()
	cfg, err := config.Parse(strings.NewReader(yaml))
	if err != nil {
		t.Fatal(err)
	}
	recorder := telemetry.New(logger)
	h := proxy.New(cfg, recorder)
	t.Cleanup(h.CloseIdleConnections)
	return fixture{h, recorder, cfg}
}

func runFixture(t *testing.T, f fixture) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(f.handler)
	t.Cleanup(s.Close)
	return s
}

func readResponse(t *testing.T, client *http.Client, r *http.Request) (int, http.Header, string) {
	t.Helper()
	res, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, res.Header, string(body)
}

func request(t *testing.T, method, url string, body io.Reader) *http.Request {
	t.Helper()
	r, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func waitFor(t *testing.T, description string, check func() bool) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for !check() {
		if time.Now().After(until) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(time.Millisecond)
	}
}

type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestForwardingAndSensitiveData(t *testing.T) {
	var logs logBuffer
	received := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		received <- fmt.Sprintf("%s %s %s %s %s %s %s %s %s %s",
			r.Method, r.RequestURI, r.Host, body, r.Header.Get("Authorization"), r.Header.Get("Cookie"),
			r.Header.Get("X-Dynamic-Hop"), r.Header.Get("Forwarded"), r.Header.Get("X-Forwarded-Port"), r.Header.Get("X-Real-IP"))
		w.Header().Set("Connection", "X-Response-Hop")
		w.Header().Set("X-Response-Hop", "discarded")
		w.Header().Set("X-End-To-End", "forwarded")
		w.WriteHeader(201)
		_, _ = io.WriteString(w, "response-secret")
	}))
	defer upstream.Close()
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	f := newFixture(t, upstream.URL+"/v1", "2s", "", slog.New(slog.NewJSONHandler(&logs, nil)))
	s := runFixture(t, f)
	r := request(t, "PATCH", s.URL+"/s%61mple/path%2Esecret?token=query-secret&v=%2f&v=%3B", strings.NewReader("body-secret"))
	r.Host = "different.example.test"
	r.Header.Set("Authorization", "Bearer auth-secret")
	r.Header.Set("Cookie", "session=cookie-secret")
	r.Header.Set("Connection", "X-Dynamic-Hop")
	r.Header.Set("X-Dynamic-Hop", "discarded")
	r.Header.Set("Forwarded", "for=forward-secret")
	r.Header.Set("X-Forwarded-Port", "123")
	r.Header.Set("X-Real-IP", "192.0.2.1")
	status, headers, body := readResponse(t, s.Client(), r)
	if status != 201 || body != "response-secret" || headers.Get("X-Response-Hop") != "" || headers.Get("X-End-To-End") != "forwarded" {
		t.Fatalf("got status %d, headers %+v, body %q", status, headers, body)
	}
	got := <-received
	want := "PATCH /v1/path%2Esecret?token=query-secret&v=%2f&v=%3B " + strings.TrimPrefix(upstream.URL, "http://") +
		" body-secret Bearer auth-secret session=cookie-secret    "
	if got != want {
		t.Fatalf("upstream request = %q; want %q", got, want)
	}
	waitFor(t, "request event", func() bool { return strings.Contains(logs.String(), `"outcome":"forwarded"`) })
	for _, secret := range []string{"path%2Esecret", "path.secret", "query-secret", "body-secret", "auth-secret", "cookie-secret", "response-secret", "forward-secret"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log contained %s", secret)
		}
	}
	if !strings.Contains(logs.String(), `"path":"/sample/[redacted]"`) {
		t.Fatalf("expected sanitised path, got %s", logs.String())
	}
}

const faultsYAML = `scenarios:
  - name: experiment
    service: synthetic
    enabled: true
    seed: 42
    rules:
      - match: {method: GET, path: /unavailable}
        fault: {type: http_error, status: 503}
      - match: {method: GET, path: /slow}
        fault: {type: latency, duration: 35ms}
      - match: {path: /rate}
        fault: {type: rate_limit, retry_after: 7}
      - match: {path: /replace}
        fault: {type: response_replacement, status: 202, content_type: text/csv, body: synthetic}
      - match: {path: /invalid}
        fault: {type: malformed_json}
      - match: {path: /never}
        fault: {type: http_error, status: 500, probability: 0}
      - match: {path: /never}
        fault: {type: http_error, status: 501}
  - name: inactive
    service: synthetic
    enabled: false
    rules:
      - fault: {type: http_error, status: 418}
`

func TestFaultsAndUpstreamOutcomes(t *testing.T) {
	var hits atomic.Uint64
	var logs logBuffer
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/genuine" || r.URL.Path == "/slow" {
			w.WriteHeader(503)
		}
		_, _ = io.WriteString(w, "real")
	}))
	defer upstream.Close()
	f := newFixture(t, upstream.URL, "2s", faultsYAML, slog.New(slog.NewJSONHandler(&logs, nil)))
	s := runFixture(t, f)
	for _, tc := range []struct {
		method, path, body string
		status             int
		contacts           uint64
	}{
		{"GET", "/unavailable", "Service Unavailable\n", 503, 0},
		{"GET", "/rate", "Too Many Requests\n", 429, 0},
		{"GET", "/replace", "synthetic", 202, 0},
		{"GET", "/invalid", `{"incomplete":`, 200, 0},
		{"HEAD", "/invalid", "", 200, 0},
		{"GET", "/slow", "real", 503, 1},
		{"GET", "/genuine", "real", 503, 1},
		{"GET", "/never", "real", 200, 1},
		{"GET", "/unmatched", "real", 200, 1},
		{"POST", "/unavailable", "real", 200, 1},
	} {
		before := hits.Load()
		start := time.Now()
		status, headers, body := readResponse(t, s.Client(), request(t, tc.method, s.URL+"/sample"+tc.path, nil))
		if status != tc.status || body != tc.body || hits.Load()-before != tc.contacts {
			t.Fatalf("%s %s: got %d %q and %d upstream calls", tc.method, tc.path, status, body, hits.Load()-before)
		}
		switch tc.path {
		case "/invalid":
			if headers.Get("Content-Type") != "application/json" || json.Valid([]byte(body)) {
				t.Fatal("expected invalid JSON with JSON content type")
			}
		case "/rate":
			if headers.Get("Retry-After") != "7" {
				t.Fatal("missing configured Retry-After")
			}
		case "/replace":
			if headers.Get("Content-Type") != "text/csv" {
				t.Fatal("missing configured content type")
			}
		case "/slow":
			if time.Since(start) < 35*time.Millisecond {
				t.Fatal("did not inject configured latency")
			}
		}
	}

	waitFor(t, "all requests recorded", func() bool { return strings.Count(logs.String(), `"msg":"request"`) == 10 })
	want := telemetry.Counts{TotalRequests: 10, ForwardedRequests: 5, InjectedFaults: 6, UpstreamErrors: 2}
	if got := f.recorder.Counts(); got != want {
		t.Fatalf("counts %+v, want %+v", got, want)
	}
	var injected, genuine, delayed bool
	for line := range strings.SplitSeq(strings.TrimSpace(logs.String()), "\n") {
		var event struct {
			Fault    string `json:"fault"`
			Outcome  string `json:"outcome"`
			Status   int    `json:"status"`
			Duration *int64 `json:"upstream_duration_us"`
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal(err)
		}
		if event.Status == 503 {
			injected = injected || event.Fault == "http_error" && event.Outcome == "injected" && event.Duration == nil
			genuine = genuine || event.Fault == "" && event.Outcome == "upstream_error" && event.Duration != nil
			delayed = delayed || event.Fault == "latency" && event.Outcome == "upstream_error"
		}
	}
	if !injected || !genuine || !delayed {
		t.Fatal("missing distinction between injected, genuine, and genuine after latency", logs.String())
	}
}

func TestRedirectAndFixedDestination(t *testing.T) {
	var redirected atomic.Uint64
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirected.Add(1)
		w.WriteHeader(200)
	}))
	defer destination.Close()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL+"/secret", http.StatusTemporaryRedirect)
	}))
	defer upstream.Close()
	f := newFixture(t, upstream.URL, "2s", "", nil)
	s := runFixture(t, f)
	client := *s.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	status, headers, _ := readResponse(t, &client, request(t, "GET", s.URL+"/sample", nil))
	if status != 307 || headers.Get("Location") != destination.URL+"/secret" || redirected.Load() != 0 {
		t.Fatalf("redirect behavior: %d %s %d", status, headers.Get("Location"), redirected.Load())
	}

	conn, err := net.DialTimeout("tcp", strings.TrimPrefix(s.URL, "http://"), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(conn, "GET %s/sample HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n", destination.URL); err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(conn)
	if err != nil || !bytes.HasPrefix(raw, []byte("HTTP/1.1 400")) || redirected.Load() != 0 {
		t.Fatalf("absolute form got %q with error %v and %d contacts", raw, err, redirected.Load())
	}
	for _, path := range []string{"/samples", "/sample/%2e%2e/example", "/sample/a%2fb", "/sample?key=a;b"} {
		status, _, _ := readResponse(t, &client, request(t, "GET", s.URL+path, nil))
		want := 400
		if path == "/samples" {
			want = 404
		}
		if status != want {
			t.Errorf("%s status %d, want %d", path, status, want)
		}
	}
}

func TestUpstreamTransportFailureAndTLS(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	unavailable := upstream.URL
	upstream.Close()
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "TLS worked")
	}))
	defer tlsServer.Close()
	for _, address := range []string{unavailable, tlsServer.URL} {
		f := newFixture(t, address, "2s", "", nil)
		s := runFixture(t, f)
		status, _, body := readResponse(t, s.Client(), request(t, "GET", s.URL+"/sample", nil))
		if status != 502 || body != "Upstream unavailable\n" {
			t.Fatalf("got %d %q", status, body)
		}
		waitFor(t, "upstream error counter", func() bool { return f.recorder.Counts().UpstreamErrors == 1 })
	}
}

func TestVerifiedHTTPSWithTrustedRoots(t *testing.T) {
	// Use a child process because testing with Go's fallback roots mutates
	// process-wide trust. No certificates are installed on the host.
	if os.Getenv("STRESSWIRE_TEST_TLS_CHILD") == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestVerifiedHTTPSWithTrustedRoots$")
		cmd.Env = append(os.Environ(), "GODEBUG=x509usefallbackroots=1", "STRESSWIRE_TEST_TLS_CHILD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("TLS subprocess: %v\n%s", err, out)
		}
		return
	}
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "TLS worked")
	}))
	defer tlsServer.Close()
	pool := x509.NewCertPool()
	pool.AddCert(tlsServer.Certificate())
	x509.SetFallbackRoots(pool)
	f := newFixture(t, tlsServer.URL, "3s", "", nil)
	s := runFixture(t, f)
	status, _, body := readResponse(t, s.Client(), request(t, "GET", s.URL+"/sample", nil))
	if status != 200 || body != "TLS worked" {
		t.Fatalf("HTTPS got %d %q", status, body)
	}
}

func TestTimeoutAndCancellation(t *testing.T) {
	started := make(chan struct{}, 2)
	ended := make(chan struct{}, 2)
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-r.Context().Done()
		ended <- struct{}{}
	}))
	defer upstream.Close()
	f := newFixture(t, upstream.URL, "250ms", "", nil)
	s := runFixture(t, f)
	status, _, _ := readResponse(t, s.Client(), request(t, "GET", s.URL+"/sample", nil))
	if status != 504 {
		t.Fatalf("deadline got %d", status)
	}
	<-started
	waitFor(t, "upstream observes timeout", func() bool { return len(ended) == 1 })
	<-ended
	waitFor(t, "timeout tracked", func() bool { return f.recorder.Counts().UpstreamErrors == 1 })

	cancelFixture := newFixture(t, upstream.URL, "3s", "", nil)
	cancelServer := runFixture(t, cancelFixture)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clientErr := make(chan error, 1)
	go func() {
		r, _ := http.NewRequestWithContext(ctx, "GET", cancelServer.URL+"/sample", nil)
		res, err := cancelServer.Client().Do(r)
		if res != nil {
			res.Body.Close()
		}
		clientErr <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream never received request")
	}
	cancel()
	if err := <-clientErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("client cancellation got %v", err)
	}
	waitFor(t, "upstream observes cancellation", func() bool { return len(ended) == 1 })
	waitFor(t, "cancellation counter", func() bool { return cancelFixture.recorder.Counts().CancelledRequests == 1 })
	if got := cancelFixture.recorder.Counts().UpstreamErrors; got != 0 {
		t.Fatalf("cancellation counted as upstream failure: %d", got)
	}
}

func TestDelayDeadlineBeforeForwarding(t *testing.T) {
	var hits atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer upstream.Close()
	f := newFixture(t, upstream.URL, "20ms", faultsYAML, nil)
	s := runFixture(t, f)
	status, _, _ := readResponse(t, s.Client(), request(t, "GET", s.URL+"/sample/slow", nil))
	if status != 504 || hits.Load() != 0 {
		t.Fatalf("latency timeout got %d and %d upstream calls", status, hits.Load())
	}
	waitFor(t, "latency fault counted", func() bool { return f.recorder.Counts().InjectedFaults == 1 })
	if got := f.recorder.Counts(); got.ForwardedRequests != 0 || got.UpstreamErrors != 0 {
		t.Fatalf("deadline before forwarding: %+v", got)
	}
}

func TestGracefulShutdown(t *testing.T) {
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	var finish sync.Once
	finishUpstream := func() { finish.Do(func() { close(release) }) }
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		select {
		case <-release:
			_, _ = io.WriteString(w, "drained")
		case <-r.Context().Done():
		}
	}))
	defer upstream.Close()
	defer finishUpstream()
	f := newFixture(t, upstream.URL, "5s", "", nil)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	serveDone := make(chan error, 1)
	go func() { serveDone <- proxy.Serve(ctx, listener, f.cfg.Server, f.handler, nil) }()
	client := &http.Client{Timeout: 4 * time.Second}
	defer client.CloseIdleConnections()
	result := make(chan string, 1)
	go func() {
		res, err := client.Get("http://" + listener.Addr().String() + "/sample")
		if err != nil {
			result <- err.Error()
			return
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		result <- fmt.Sprintf("%d %s %v", res.StatusCode, b, err)
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	stop()
	waitFor(t, "listener stops accepting", func() bool {
		conn, err := net.DialTimeout("tcp", listener.Addr().String(), 100*time.Millisecond)
		if err != nil {
			return true
		}
		conn.Close()
		return false
	})
	select {
	case err := <-serveDone:
		t.Fatalf("server exited before active request drained: %v", err)
	default:
	}
	finishUpstream()
	if got := <-result; got != "200 drained <nil>" {
		t.Fatalf("request result %s", got)
	}
	select {
	case err := <-serveDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestStreamCancellationAndOverload(t *testing.T) {
	upstreamDone := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "first chunk")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
			return
		}
		<-r.Context().Done()
		close(upstreamDone)
	}))
	defer upstream.Close()
	f := parseFixture(t, fmt.Sprintf(`server: {max_concurrent_requests: 1}
services:
  - {name: synthetic, route: /sample, upstream: %q, timeout: 3s}
`, upstream.URL), nil)
	s := runFixture(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := request(t, "GET", s.URL+"/sample", nil).WithContext(ctx)
	res, err := s.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	chunk := make([]byte, len("first chunk"))
	if _, err := io.ReadFull(res.Body, chunk); err != nil || string(chunk) != "first chunk" {
		t.Fatalf("stream first chunk: %q %v", chunk, err)
	}
	status, _, _ := readResponse(t, s.Client(), request(t, "GET", s.URL+"/sample", nil))
	if status != 503 {
		t.Fatalf("overload status %d, want 503", status)
	}
	cancel()
	select {
	case <-upstreamDone:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream stream did not cancel")
	}
	waitFor(t, "stream cancellation counter", func() bool { return f.recorder.Counts().CancelledRequests == 1 })
	want := telemetry.Counts{TotalRequests: 2, ForwardedRequests: 1, CancelledRequests: 1}
	if got := f.recorder.Counts(); got != want {
		t.Fatalf("stream counters %+v, want %+v", got, want)
	}
}

func TestTruncatedUpstreamBody(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(200)
		_, _ = io.WriteString(w, "short")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	f := newFixture(t, upstream.URL, "2s", "", nil)
	s := runFixture(t, f)
	// Force the proxy to send committed headers before the upstream closes.
	res, err := s.Client().Get(s.URL + "/sample")
	if res != nil {
		defer res.Body.Close()
		_, err = io.ReadAll(res.Body)
	}
	if err == nil {
		t.Fatal("client did not observe the aborted response stream")
	}
	waitFor(t, "upstream failure counter", func() bool { return f.recorder.Counts().UpstreamErrors == 1 })
}

func TestCancellationDuringInjectedDelay(t *testing.T) {
	started := make(chan struct{})
	cancelled := make(chan struct{})
	var hits atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer upstream.Close()
	scenario := strings.Replace(faultsYAML, "duration: 35ms", "duration: 2s", 1)
	f := newFixture(t, upstream.URL, "3s", scenario, nil)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(observeDeadline{Context: r.Context(), started: started})
		f.handler.ServeHTTP(w, r)
		close(cancelled)
	}))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := request(t, "GET", s.URL+"/sample/slow", nil).WithContext(ctx)
	go func() {
		res, _ := s.Client().Do(r)
		if res != nil {
			res.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("did not start request context")
	}
	cancel()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("delay did not cancel")
	}
	if hits.Load() != 0 || f.recorder.Counts().CancelledRequests != 1 {
		t.Fatalf("cancelled delay reached upstream or missed telemetry: hits=%d counts=%+v", hits.Load(), f.recorder.Counts())
	}
}

type observeDeadline struct {
	context.Context
	started chan struct{}
}

func (c observeDeadline) Deadline() (time.Time, bool) {
	select {
	case <-c.started:
	default:
		close(c.started)
	}
	return c.Context.Deadline()
}

func TestConcurrentLargeResponseIsolation(t *testing.T) {
	payloads := [2]string{strings.Repeat("synthetic response alpha\n", 5000), strings.Repeat("synthetic response beta\n", 5500)}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := 0
		if r.URL.Path == "/other" {
			index = 1
		}
		_, _ = io.WriteString(w, payloads[index])
	}))
	defer upstream.Close()
	fixture := newFixture(t, upstream.URL, "5s", "", nil)
	proxy := runFixture(t, fixture)
	var group sync.WaitGroup
	for i := range 12 {
		group.Go(func() {
			path := "/sample/first"
			if i%2 == 1 {
				path = "/sample/other"
			}
			response, err := proxy.Client().Get(proxy.URL + path)
			if err != nil {
				t.Error(err)
				return
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil || response.StatusCode != 200 || string(body) != payloads[i%2] {
				t.Errorf("large response %d: status %d, bytes %d, read error %v", i, response.StatusCode, len(body), err)
			}
		})
	}
	group.Wait()
}
