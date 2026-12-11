package management

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/control"
	"github.com/fdasabino/stresswire/internal/storage"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

const apiTestHost = "127.0.0.1:8082"
const apiTestToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
const testService = `{"name":"bank","route":"/bank","upstream":"http://127.0.0.1:9000","timeout":"2s"}`
const testScenario = `{"name":"delay","service":"bank","seed":"-9223372036854775808","rules":[{"match":{"method":"GET","path":"/accounts"},"fault":{"type":"latency","duration":"5ms","probability":0.3}}]}`

type apiFixture struct {
	api   *API
	store *storage.Store
	logs  *bytes.Buffer
}

func newAPIFixture(t *testing.T) apiFixture {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(t.Context(), filepath.Join(dir, "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	recent := &telemetry.Recent{}
	recorder := telemetry.NewWithEvents(nil, recent)
	controller, proxyHandler, err := control.New(t.Context(), store, config.Document{}, recorder, recent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(proxyHandler.CloseIdleConnections)
	var logs bytes.Buffer
	return apiFixture{New(apiTestHost, apiTestToken, "", controller, recorder, recent, slog.New(slog.NewJSONHandler(&logs, nil))), store, &logs}
}

func createRequest(method, path, body, media, tag string) *http.Request {
	r := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	r.Host = apiTestHost
	r.RemoteAddr = "127.0.0.1:9876"
	r.Header.Set("Authorization", "Bearer "+apiTestToken)
	if tag != "" {
		r.Header.Set("If-Match", tag)
	}
	if media != "" {
		r.Header.Set("Content-Type", media)
	}
	return r
}

func (f apiFixture) serve(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	return w
}

func (f apiFixture) expect(t *testing.T, status int, method, path, body, media, tag string) *httptest.ResponseRecorder {
	t.Helper()
	w := f.serve(createRequest(method, path, body, media, tag))
	if w.Code != status {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, w.Code, status, w.Body)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %s may be cached", method, path)
	}
	if status >= 400 {
		var envelope struct{ Error apiError }
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || envelope.Error.Code == "" {
			t.Fatalf("malformed error %q: %v", w.Body, err)
		}
	}
	return w
}

func TestAPIResourceLifecycle(t *testing.T) {
	f := newAPIFixture(t)
	initial := f.expect(t, 200, "GET", "/status", "", "", "").Header().Get("ETag")
	if initial != etag(1) {
		t.Fatalf("initial tag %q", initial)
	}
	f.expect(t, 428, "POST", "/services", testService, "application/json", "")
	f.expect(t, 400, "POST", "/services", testService, "application/json", `W/"rev-1"`)
	created := f.expect(t, 201, "POST", "/services", testService, "application/json", initial)
	if created.Header().Get("Location") != prefix+"/services/bank" || created.Header().Get("ETag") != etag(2) {
		t.Fatalf("unexpected create headers %v", created.Header())
	}
	f.expect(t, 412, "POST", "/scenarios", testScenario, "application/json", initial)
	f.expect(t, 409, "POST", "/services", testService, "application/json", etag(2))
	dupeRoute := strings.Replace(testService, `"bank"`, `"other"`, 1)
	f.expect(t, 422, "POST", "/services", dupeRoute, "application/json", etag(2))
	f.expect(t, 422, "PUT", "/services/bank", dupeRoute, "application/json", etag(2))
	f.expect(t, 200, "GET", "/services/bank", "", "", "")
	f.expect(t, 200, "GET", "/services?limit=1&offset=0", "", "", "")
	f.expect(t, 400, "GET", "/services?limit=1&limit=2", "", "", "")
	f.expect(t, 404, "GET", "/services/unknown", "", "", "")
	f.expect(t, 405, "PATCH", "/services/bank", "", "", "")
	f.expect(t, 200, "PUT", "/services/bank", strings.Replace(testService, "2s", "4s", 1), "application/json", etag(2))
	f.expect(t, 201, "POST", "/scenarios", testScenario, "application/json", etag(3))
	f.expect(t, 200, "GET", "/scenarios", "", "", "")
	one := f.expect(t, 200, "GET", "/scenarios/delay", "", "", "")
	if !strings.Contains(one.Body.String(), `"seed":"-9223372036854775808"`) || !strings.Contains(one.Body.String(), `"duration":"5ms"`) {
		t.Fatalf("scenario representation %s", one.Body)
	}
	f.expect(t, 409, "DELETE", "/services/bank", "", "", etag(4))
	f.expect(t, 200, "POST", "/scenarios/delay/activate", "", "", etag(4))
	active := f.expect(t, 200, "POST", "/scenarios/delay/activate", "", "", etag(5))
	if active.Header().Get("ETag") != etag(5) {
		t.Fatal("duplicate activation changed revision")
	}
	second := strings.Replace(testScenario, `"delay"`, `"other"`, 1)
	f.expect(t, 201, "POST", "/scenarios", second, "application/json", etag(5))
	f.expect(t, 409, "POST", "/scenarios/other/activate", "", "", etag(6))
	f.expect(t, 200, "POST", "/scenarios/delay/deactivate", "", "", etag(6))
	f.expect(t, 200, "PUT", "/scenarios/delay", strings.Replace(testScenario, "5ms", "7ms", 1), "application/json", etag(7))
	f.expect(t, 200, "DELETE", "/scenarios/other", "", "", etag(8))
	f.expect(t, 200, "DELETE", "/scenarios/delay", "", "", etag(9))
	f.expect(t, 200, "DELETE", "/services/bank", "", "", etag(10))
	f.expect(t, 404, "GET", "/services/bank", "", "", "")
	f.expect(t, 200, "GET", "/metrics", "", "", "")
	changes := f.expect(t, 200, "GET", "/events?after=0&limit=100", "", "", "")
	for _, action := range []string{"service_created", "service_updated", "scenario_activated", "scenario_deactivated", "service_deleted"} {
		if !strings.Contains(changes.Body.String(), action) {
			t.Fatalf("missing %s event: %s", action, changes.Body)
		}
	}
	history := f.expect(t, 200, "GET", "/config/revisions?limit=2", "", "", "")
	if !strings.Contains(history.Body.String(), `"next_before":10`) {
		t.Fatalf("revision cursor %s", history.Body)
	}
}

func TestAPIImportExportValidateAndRollback(t *testing.T) {
	f := newAPIFixture(t)
	yaml := "services: [{name: bank, route: /bank, upstream: 'http://localhost:9000', timeout: 1s}]\n"
	f.expect(t, 200, "POST", "/config/validate", yaml, "application/yaml", "")
	if f.api.control.View().Revision.ID != 1 {
		t.Fatal("validation mutated revision")
	}
	f.expect(t, 200, "POST", "/config/import", yaml, "application/yaml", etag(1))
	f.expect(t, 422, "POST", "/config/import", strings.Replace(yaml, "http:", "file:", 1), "application/yaml", etag(2))
	f.expect(t, 422, "POST", "/config/validate", "server: {listen: '127.0.0.1:9876'}\n"+yaml, "application/yaml", "")
	f.expect(t, 400, "POST", "/config/import", "services: [secret-marker", "application/yaml", etag(2))
	cfg := f.expect(t, 200, "GET", "/config", "", "", "")
	if !strings.Contains(cfg.Body.String(), `"read_timeout":"30s"`) || cfg.Header().Get("ETag") != etag(2) {
		t.Fatalf("configuration %s", cfg.Body)
	}
	export := f.expect(t, 200, "GET", "/config/export", "", "", "")
	if export.Header().Get("Content-Type") != "application/yaml" || !strings.Contains(export.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("export headers %v", export.Header())
	}
	if _, err := config.Parse(bytes.NewReader(export.Body.Bytes())); err != nil {
		t.Fatalf("export incompatible with file mode: %v\n%s", err, export.Body)
	}
	importAgain := f.expect(t, 200, "POST", "/config/import", export.Body.String(), "application/yaml", etag(2))
	if importAgain.Header().Get("ETag") != etag(2) {
		t.Fatal("unchanged YAML created a revision")
	}
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	failed := f.expect(t, 503, "POST", "/config/import", "services: []\n", "application/yaml", etag(2))
	f.expect(t, 200, "GET", "/services/bank", "", "", "")
	if f.api.control.View().Revision.ID != 2 || strings.Contains(failed.Body.String(), "database is closed") ||
		strings.Contains(f.logs.String(), "secret-marker") || strings.Contains(f.logs.String(), apiTestToken) ||
		!strings.Contains(f.logs.String(), "storage_failure") {
		t.Fatal("storage failure leaked sensitive data or changed the live state")
	}
}

func TestAPISecurity(t *testing.T) {
	f := newAPIFixture(t)
	for _, tc := range []struct {
		name   string
		modify func(*http.Request)
		want   int
	}{
		{"missing auth", func(r *http.Request) { r.Header.Del("Authorization") }, 401},
		{"bad auth", func(r *http.Request) { r.Header.Set("Authorization", "Bearer secret-marker") }, 401},
		{"duplicate auth", func(r *http.Request) { r.Header.Add("Authorization", "Bearer "+apiTestToken) }, 401},
		{"rebound host", func(r *http.Request) { r.Host = "synthetic.test:8082" }, 403},
		{"hostname alias", func(r *http.Request) { r.Host = "localhost:8082" }, 403},
		{"remote peer", func(r *http.Request) { r.RemoteAddr = "192.0.2.1:1987" }, 403},
		{"forwarded peer", func(r *http.Request) { r.RemoteAddr = "192.0.2.1:1987"; r.Header.Set("X-Forwarded-For", "127.0.0.1") }, 403},
		{"origin", func(r *http.Request) { r.Header.Set("Origin", "http://synthetic.test") }, 403},
		{"null origin", func(r *http.Request) { r.Header.Set("Origin", "null") }, 403},
		{"same origin", func(r *http.Request) { r.Header.Set("Origin", "http://"+apiTestHost) }, 403},
		{"browser metadata", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") }, 403},
		{"cookie auth", func(r *http.Request) { r.Header.Del("Authorization"); r.Header.Set("Cookie", "token="+apiTestToken) }, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := createRequest("GET", "/config/export", "", "", "")
			tc.modify(r)
			w := f.serve(r)
			if w.Code != tc.want || w.Header().Get("Access-Control-Allow-Origin") != "" || strings.Contains(w.Body.String(), "secret-marker") {
				t.Fatalf("unexpected security response %d %v %s", w.Code, w.Header(), w.Body)
			}
			if tc.want == 401 && w.Header().Get("WWW-Authenticate") == "" {
				t.Fatal("missing bearer challenge")
			}
		})
	}
	preflight := createRequest("OPTIONS", "/services", "", "", "")
	preflight.Header.Set("Origin", "http://synthetic.test")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	if w := f.serve(preflight); w.Code != 403 || w.Header().Get("Access-Control-Allow-Methods") != "" {
		t.Fatalf("preflight response: %d %v", w.Code, w.Header())
	}
	f.expect(t, 400, "GET", "/services/%62ank", "", "", "")
	f.expect(t, 400, "GET", "/services/../config", "", "", "")
	f.expect(t, 400, "GET", "/health", "body", "", "")
	f.expect(t, 415, "POST", "/services", testService, "text/plain", etag(1))
	f.expect(t, 413, "POST", "/services", strings.Repeat("x", config.MaxDocumentSize+1), "application/json", etag(1))
	r := createRequest("POST", "/services", "", "application/json", etag(1))
	r.ContentLength = -1
	r.TransferEncoding = []string{"chunked"}
	r.Body = io.NopCloser(strings.NewReader(strings.Repeat("x", config.MaxDocumentSize+1)))
	if w := f.serve(r); w.Code != 413 {
		t.Fatalf("chunked limit status = %d", w.Code)
	}
	for _, body := range []string{
		`null`, `[]`, `{}` + testService, `{"name":"bank","name":"other"}`, `{"NAME":"bank"}`, `{"timeout":null}`,
		`{"name":"bank","secret-marker":"echo forbidden"}`,
	} {
		w := f.expect(t, 400, "POST", "/services", body, "application/json", etag(1))
		if strings.Contains(w.Body.String(), "secret-marker") {
			t.Fatal("JSON parser echoed input")
		}
	}
	if f.api.control.View().Revision.ID != 1 {
		t.Fatal("unauthorised or invalid operation committed")
	}
}

func TestConcurrentManagementRequests(t *testing.T) {
	f := newAPIFixture(t)
	const contenders = 10
	var wg sync.WaitGroup
	results := make(chan int, contenders)
	for i := range contenders {
		wg.Go(func() {
			name := fmt.Sprintf("bank-%d", i)
			body := fmt.Sprintf(`{"name":%q,"route":%q,"upstream":"http://127.0.0.1:9000"}`, name, "/"+name)
			results <- f.serve(createRequest("POST", "/services", body, "application/json", etag(1))).Code
		})
	}
	wg.Wait()
	close(results)
	counts := make(map[int]int)
	for result := range results {
		counts[result]++
	}
	if counts[201] != 1 || counts[412] != contenders-1 || f.api.control.View().Revision.ID != 2 {
		t.Fatalf("unexpected writers: %+v", counts)
	}
}

func FuzzDecodeManagementJSON(f *testing.F) {
	for _, seed := range []string{testScenario, `{"name":"duplicate","name":"again"}`, `{"seed":"9223372036854775808"}`, `{"unknown":null}`, `{"rules":[{"fault":{"duration":"bad"}}]}`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > config.MaxDocumentSize {
			return
		}
		var scenario config.ScenarioDefinition
		if decodeObject([]byte(input), &scenario) {
			doc := config.Document{Scenarios: []config.ScenarioDefinition{scenario}}
			_, _ = doc.Compile(true)
		}
	})
}

type slowWriter struct {
	*httptest.ResponseRecorder
	writing chan struct{}
	release chan struct{}
}

func (w slowWriter) Write(body []byte) (int, error) {
	close(w.writing)
	<-w.release
	return w.ResponseRecorder.Write(body)
}

func TestSlowEventReaderDoesNotBlockRecording(t *testing.T) {
	f := newAPIFixture(t)
	w := slowWriter{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
	release := sync.OnceFunc(func() { close(w.release) })
	defer release()
	f.api.recorder.Record(telemetry.Event{ID: f.api.recorder.Start()})
	served := make(chan struct{})
	go func() {
		f.api.ServeHTTP(w, createRequest("GET", "/events", "", "", ""))
		close(served)
	}()
	select {
	case <-w.writing:
	case <-time.After(2 * time.Second):
		t.Fatal("event response did not reach the simulated slow connection")
	}
	wrote := make(chan struct{})
	go func() {
		for range 2 * telemetry.EventCapacity {
			f.api.recorder.Record(telemetry.Event{ID: f.api.recorder.Start()})
		}
		close(wrote)
	}()
	select {
	case <-wrote:
	case <-time.After(2 * time.Second):
		t.Fatal("slow event response blocked event writers")
	}
	if f.api.recent.Read(0, 1).Dropped != telemetry.EventCapacity+1 {
		t.Fatal("event buffer did not overwrite old entries")
	}
	release()
	<-served
}
