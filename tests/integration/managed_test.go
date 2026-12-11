package integration

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/control"
	"github.com/stresswire/stresswire/internal/management"
	"github.com/stresswire/stresswire/internal/storage"
	"github.com/stresswire/stresswire/internal/telemetry"
)

const managementTestToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type managedFixture struct {
	proxy, management *httptest.Server
	control           *control.Control
	recorder          *telemetry.Recorder
	recent            *telemetry.Recent
	stop              func()
}

func privateDatabase(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "stresswire.db")
}

func startManaged(t *testing.T, path, yaml string, logger *slog.Logger) managedFixture {
	t.Helper()
	doc, err := config.ParseDocument(strings.NewReader(yaml))
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	recent := &telemetry.Recent{}
	recorder := telemetry.NewWithEvents(logger, recent)
	controller, handler, err := control.New(t.Context(), db, doc, recorder, recent)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewServer(handler)
	api := httptest.NewUnstartedServer(nil)
	api.Config.Handler = management.New(api.Listener.Addr().String(), managementTestToken, controller, recorder, recent, logger)
	api.Start()
	stop := sync.OnceFunc(func() {
		api.Close()
		proxy.Close()
		handler.CloseIdleConnections()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	return managedFixture{proxy, api, controller, recorder, recent, stop}
}

func (f managedFixture) call(t *testing.T, want int, method, path, body string, revision uint64) string {
	t.Helper()
	r := request(t, method, f.management.URL+"/api/v1"+path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+managementTestToken)
	if revision != 0 {
		r.Header.Set("If-Match", fmt.Sprintf(`"rev-%d"`, revision))
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	status, _, content := readResponse(t, f.management.Client(), r)
	if status != want {
		t.Fatalf("%s %s: %d want %d: %s", method, path, status, want, content)
	}
	return content
}

func (f managedFixture) traffic(t *testing.T, path string) (int, string) {
	t.Helper()
	r := request(t, "GET", f.proxy.URL+path, nil)
	status, _, body := readResponse(t, f.proxy.Client(), r)
	return status, body
}

func TestManagedSnapshotRetainsDeletedService(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/held" {
			close(entered)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = io.WriteString(w, "original upstream")
	}))
	t.Cleanup(upstream.Close)
	f := startManaged(t, privateDatabase(t), fmt.Sprintf("services: [{name: bank, route: /bank, upstream: %q, timeout: 5s}]\n", upstream.URL), nil)
	t.Cleanup(unblock)
	requestDone := make(chan string, 1)
	go func() {
		res, err := f.proxy.Client().Get(f.proxy.URL + "/bank/held")
		if err != nil {
			requestDone <- err.Error()
			return
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		requestDone <- fmt.Sprintf("%d %s %v", res.StatusCode, body, err)
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("original request did not reach upstream")
	}
	update := fmt.Sprintf(`{"name":"bank","route":"/changed","upstream":%q,"timeout":"5s"}`, upstream.URL)
	f.call(t, 200, "PUT", "/services/bank", update, 1)
	if status, _ := f.traffic(t, "/bank/next"); status != 404 {
		t.Fatalf("old route status %d", status)
	}
	if status, _ := f.traffic(t, "/changed/next"); status != 200 {
		t.Fatalf("new route status %d", status)
	}
	f.call(t, 200, "DELETE", "/services/bank", "", 2)
	if status, _ := f.traffic(t, "/changed/next"); status != 404 {
		t.Fatalf("removed route status %d", status)
	}
	unblock()
	select {
	case got := <-requestDone:
		if got != "200 original upstream <nil>" {
			t.Fatalf("in-flight request changed: %s", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("original request did not complete")
	}
	waitFor(t, "held request event", func() bool {
		for _, event := range f.recent.Read(0, 100).Items {
			if event.Request != nil && event.Request.ID == 1 {
				return event.Request.Revision == 1 && event.Request.Service == "bank"
			}
		}
		return false
	})
}

func TestManagedActivationStreamAndRestart(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			w.WriteHeader(502)
			return
		}
		w.WriteHeader(200)
	}))
	t.Cleanup(upstream.Close)
	db := privateDatabase(t)
	yaml := fmt.Sprintf("services: [{name: bank, route: /bank, upstream: %q}]\n", upstream.URL)
	var logs logBuffer
	f := startManaged(t, db, yaml, slog.New(slog.NewJSONHandler(&logs, nil)))
	body := `{"name":"flaky","service":"bank","seed":"42","rules":[{"match":{"method":"GET","path":"/accounts"},"fault":{"type":"http_error","status":503,"probability":0.5}}]}`
	f.call(t, 201, "POST", "/scenarios", body, 1)
	if status, _ := f.traffic(t, "/bank/accounts"); status != 200 {
		t.Fatal("disabled scenario changed traffic")
	}
	f.call(t, 200, "POST", "/scenarios/flaky/activate", "", 2)
	rng := rand.New(rand.NewSource(42))
	check := func(f managedFixture, rng *rand.Rand) {
		t.Helper()
		want := 200
		if rng.Float64() < 0.5 {
			want = 503
		}
		if status, _ := f.traffic(t, "/bank/accounts"); status != want {
			t.Fatalf("seeded draw status %d, want %d", status, want)
		}
	}
	for i := range 16 {
		if i == 5 {
			f.call(t, 201, "POST", "/services", fmt.Sprintf(`{"name":"other","route":"/other","upstream":%q}`, upstream.URL), 3)
		}
		check(f, rng)
	}
	withSeed := strings.NewReplacer(`"42"`, `"17"`, `"seed"`, `"enabled":true,"seed"`).Replace(body)
	f.call(t, 200, "PUT", "/scenarios/flaky", withSeed, 4)
	check(f, rand.New(rand.NewSource(17)))
	f.call(t, 200, "POST", "/scenarios/flaky/deactivate", "", 5)
	if status, _ := f.traffic(t, "/bank/accounts"); status != 200 {
		t.Fatal("deactivation failed")
	}
	f.call(t, 200, "POST", "/scenarios/flaky/activate", "", 6)
	check(f, rand.New(rand.NewSource(17)))
	f.stop()

	restarted := startManaged(t, db, yaml, nil)
	if revision := restarted.control.View().Revision.ID; revision != 7 {
		t.Fatalf("restart revision %d", revision)
	}
	if services := restarted.call(t, 200, "GET", "/services", "", 0); !strings.Contains(services, `"other"`) {
		t.Fatalf("restart lost edited catalog %s", services)
	}
	check(restarted, rand.New(rand.NewSource(17)))
	// An injected latency and a real 502 belong to the same request event.
	delay := `{"name":"flaky","service":"bank","enabled":true,"rules":[{"match":{"path":"/bad"},"fault":{"type":"latency","duration":"5ms"}}]}`
	restarted.call(t, 200, "PUT", "/scenarios/flaky", delay, 7)
	r := request(t, "GET", restarted.proxy.URL+"/bank/bad?credential=redaction-marker", nil)
	r.Header.Set("Authorization", "Bearer redaction-marker")
	r.Header.Set("Cookie", "secret=redaction-marker")
	status, _, _ := readResponse(t, restarted.proxy.Client(), r)
	if status != 502 {
		t.Fatalf("upstream failure status %d", status)
	}
	waitFor(t, "injected delay with upstream failure", func() bool {
		return restarted.recorder.Counts().UpstreamErrors == 1 &&
			restarted.recent.Read(0, 100).Latest >= 3
	})
	events := restarted.call(t, 200, "GET", "/events", "", 0)
	if !strings.Contains(events, `"fault":"latency","outcome":"upstream_error","forwarded":true,"upstream_error":true`) ||
		strings.Contains(events, "redaction-marker") || strings.Contains(events, `/bad`) || strings.Contains(logs.String(), managementTestToken) {
		t.Fatalf("misclassified or unsafe events: %s", events)
	}
}

func TestManagedStreamConcurrentTrafficAndEdits(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(upstream.Close)
	yaml := fmt.Sprintf("services: [{name: bank, route: /bank, upstream: %q}]\n", upstream.URL)
	f := startManaged(t, privateDatabase(t), yaml, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stream := request(t, "GET", f.management.URL+"/api/v1/events/stream", nil).WithContext(ctx)
	stream.Header.Set("Authorization", "Bearer "+managementTestToken)
	res, err := f.management.Client().Do(stream)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("event stream response %d %v", res.StatusCode, res.Header)
	}
	reader := bufio.NewReader(res.Body)
	if line, err := reader.ReadString('\n'); err != nil || !strings.HasPrefix(line, "id: ") {
		t.Fatalf("event stream did not start: %s (%v)", line, err)
	}
	f.call(t, 201, "POST", "/scenarios", `{"name":"delay","service":"bank","rules":[{"fault":{"type":"latency","duration":"1ms"}}]}`, 1)
	f.call(t, 200, "POST", "/scenarios/delay/activate", "", 2)
	var group sync.WaitGroup
	results := make(chan error, 16)
	for range cap(results) {
		group.Go(func() {
			response, err := f.proxy.Client().Get(f.proxy.URL + "/bank/accounts?private=redaction-marker")
			if err != nil {
				results <- err
				return
			}
			_, err = io.Copy(io.Discard, response.Body)
			closeErr := response.Body.Close()
			if err != nil || closeErr != nil || response.StatusCode != 502 {
				results <- fmt.Errorf("proxy result %d: read=%v close=%v", response.StatusCode, err, closeErr)
			}
		})
	}
	f.call(t, 201, "POST", "/services", fmt.Sprintf(`{"name":"second","route":"/second","upstream":%q}`, upstream.URL), 3)
	group.Wait()
	close(results)
	for err := range results {
		t.Error(err)
	}
	var traffic, changes int
	for traffic < cap(results) || changes < 3 {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended with traffic=%d changes=%d: %v", traffic, changes, err)
		}
		if strings.HasPrefix(line, "data: ") {
			body := strings.TrimSpace(strings.TrimPrefix(line, "data: "))
			if strings.Contains(body, "redaction-marker") {
				t.Fatal("stream retained a sensitive query parameter")
			}
			if strings.Contains(body, `"kind":"request_completed"`) {
				if !strings.Contains(body, `"fault":"latency"`) || !strings.Contains(body, `"upstream_error":true`) {
					t.Fatalf("injected latency and genuine upstream failure separated: %s", body)
				}
				traffic++
			}
			if strings.Contains(body, `"kind":"configuration_changed"`) {
				changes++
			}
		}
	}
	counts := f.recorder.Counts()
	if counts.TotalRequests != 16 || counts.UpstreamErrors != 16 || counts.InjectedFaults != 16 {
		t.Fatalf("stream altered process counters: %+v", counts)
	}
}
