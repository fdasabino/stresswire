package management

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stresswire/stresswire/internal/telemetry"
)

type capturedStream struct {
	ctx      context.Context
	headers  http.Header
	frames   chan string
	deadline time.Time
}

func (w *capturedStream) Header() http.Header { return w.headers }
func (w *capturedStream) WriteHeader(_ int)   {}
func (w *capturedStream) FlushError() error   { return nil }
func (w *capturedStream) SetWriteDeadline(deadline time.Time) error {
	w.deadline = deadline
	return nil
}
func (w *capturedStream) Write(body []byte) (int, error) {
	if w.deadline.IsZero() {
		return 0, fmt.Errorf("stream wrote without a deadline")
	}
	timer := time.NewTimer(time.Until(w.deadline))
	defer timer.Stop()
	select {
	case <-w.ctx.Done():
		return 0, w.ctx.Err()
	case <-timer.C:
		return 0, os.ErrDeadlineExceeded
	case w.frames <- string(body):
		return len(body), nil
	}
}

type streamReader struct {
	*captureHandle
	t *testing.T
}

type captureHandle struct {
	output *capturedStream
	cancel context.CancelFunc
	done   chan struct{}
}

func openCapture(t *testing.T, f apiFixture, req *http.Request, buffered int) streamReader {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	output := &capturedStream{ctx: ctx, headers: make(http.Header), frames: make(chan string, buffered)}
	h := &captureHandle{output: output, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(h.done)
		f.api.ServeHTTP(output, req.WithContext(ctx))
	}()
	reader := streamReader{captureHandle: h, t: t}
	t.Cleanup(func() { cancel(); reader.finished() })
	return reader
}

func (r streamReader) finished() {
	r.t.Helper()
	select {
	case <-r.done:
	case <-time.After(4 * time.Second):
		r.t.Error("event stream did not release its handler")
	}
}

func (r streamReader) next() string {
	r.t.Helper()
	select {
	case frame := <-r.output.frames:
		return frame
	case <-time.After(4 * time.Second):
		r.t.Fatal("stream did not produce the expected frame")
		return ""
	}
}

func (r streamReader) expect(kind string, sequence uint64) (string, any) {
	r.t.Helper()
	frame := r.next()
	fields := strings.Split(frame, "\n")
	if len(fields) != 5 || !strings.HasPrefix(fields[0], "id: ") || fields[1] != "event: "+kind || !strings.HasPrefix(fields[2], "data: ") {
		r.t.Fatalf("unexpected SSE frame %q", frame)
	}
	id := fields[0][len("id: "):]
	cur, ok := parseCursor(id)
	if !ok || cur.sequence != sequence {
		r.t.Fatalf("unexpected cursor %q, want sequence %d", id, sequence)
	}
	var value any
	if err := json.Unmarshal([]byte(fields[2][len("data: "):]), &value); err != nil {
		r.t.Fatal(err)
	}
	return id, value
}

func TestStreamReplayGapAndRestart(t *testing.T) {
	f := newAPIFixture(t)
	contract := readContract(t)
	streamResponses := contract["paths"].(schemaMap)["/events/stream"].(schemaMap)["get"].(schemaMap)["responses"].(schemaMap)
	checkData := func(kind string, value any) {
		t.Helper()
		response := streamResponses["200"].(schemaMap)
		schema := response["x-event-data"].(schemaMap)[kind].(schemaMap)
		if err := checkShape(contract, schema, value); err != nil {
			t.Fatalf("%s SSE data: %v", kind, err)
		}
	}
	for i := range telemetry.EventCapacity + 5 {
		f.api.recent.RecordChange(telemetry.Change{Revision: uint64(i + 1), Action: "imported"})
	}
	request := createRequest("GET", "/events/stream?cursor="+f.api.processID+":3", "", "", "")
	request.Header.Set("Last-Event-ID", f.api.processID+":1")
	reader := openCapture(t, f, request, 4)
	_, ready := reader.expect("ready", 1)
	checkData("ready", ready)
	if media := reader.output.headers.Get("Content-Type"); !strings.HasPrefix(media, "text/event-stream") {
		t.Fatalf("unexpected SSE media type %q", media)
	}
	_, gap := reader.expect("gap", 5)
	checkData("gap", gap)
	g := gap.(map[string]any)
	if g["first_missing"] != float64(2) || g["last_missing"] != float64(5) || g["earliest"] != float64(6) {
		t.Fatalf("unexpected gap %v", g)
	}
	id, change := reader.expect("configuration_changed", 6)
	checkData("configuration_changed", change)
	reader.cancel()
	reader.finished()

	resume := createRequest("GET", "/events/stream", "", "", "")
	resume.Header.Set("Last-Event-ID", id)
	next := openCapture(t, f, resume, 4)
	next.expect("ready", 6)
	next.expect("configuration_changed", 7)
	next.cancel()
	next.finished()

	restarted := newAPIFixture(t)
	if restarted.api.processID == f.api.processID {
		t.Fatal("process identity was reused")
	}
	restarted.api.recorder.Record(telemetry.Event{
		ID: 1, Revision: 1, Status: 502, Outcome: telemetry.UpstreamFailure, Started: time.Now(),
		Method: "GET", Path: "/sample/[redacted]", Forwarded: true, UpstreamError: true, Fault: "latency",
	})
	restart := openCapture(t, restarted, resume.Clone(t.Context()), 4)
	resetID, reset := restart.expect("reset", 1)
	checkData("reset", reset)
	process, _ := parseCursor(resetID)
	if process.process != restarted.api.processID || reset.(map[string]any)["reason"] != "process_changed" {
		t.Fatalf("unexpected reset %s %v", resetID, reset)
	}
	restart.expect("ready", 1)
	tail := restarted.api.recorder
	tail.Record(telemetry.Event{ID: 2, Revision: 1, Status: 200, Outcome: telemetry.Forwarded, Started: time.Now(), Method: "GET", Path: "/sample/[redacted]"})
	_, event := restart.expect("request_completed", 2)
	checkData("request_completed", event)

	ahead := createRequest("GET", "/events/stream?cursor="+restarted.api.processID+":99", "", "", "")
	forward := openCapture(t, restarted, ahead, 4)
	_, reset = forward.expect("reset", 2)
	if reset.(map[string]any)["reason"] != "cursor_ahead" {
		t.Fatal("ahead cursor was not reset")
	}
}

func TestStreamAuthCapacityAndCleanup(t *testing.T) {
	f := newAPIFixture(t)
	f.api.heartbeat = 10 * time.Millisecond
	unauthorised := createRequest("GET", "/events/stream", "", "", "")
	unauthorised.Header.Del("Authorization")
	wantCode(t, f, 401, unauthorised)
	wrongOrigin := browserRequest("GET", "/events/stream", "", f.openSession(t).Session)
	wrongOrigin.Header.Set("Origin", "http://127.0.0.1:8083")
	wantCode(t, f, 403, wrongOrigin)
	for _, path := range []string{
		"/events/stream?cursor=unknown", "/events/stream?access_token=secret",
		"/events/stream?cursor=" + f.api.processID + ":0&cursor=" + f.api.processID + ":1",
	} {
		f.expect(t, 400, "GET", path, "", "", "")
	}
	f.expect(t, 405, "HEAD", "/events/stream", "", "", "")
	client := createRequest("GET", "/events/stream", "", "", "")
	var streams []streamReader
	for range maxEventStreams {
		reader := openCapture(t, f, client.Clone(t.Context()), 1)
		reader.expect("ready", 0)
		streams = append(streams, reader)
	}
	f.expect(t, 503, "GET", "/events/stream", "", "", "")
	f.expect(t, 200, "GET", "/status", "", "", "")
	if hb := streams[0].next(); hb != ": heartbeat\n\n" {
		t.Fatalf("unexpected heartbeat %q", hb)
	}
	streams[0].cancel()
	streams[0].finished()
	browser := f.openSession(t)
	events := openCapture(t, f, browserRequest("GET", "/events/stream", "", browser.Session), 1)
	events.expect("ready", 0)
	wantCode(t, f, 204, browserRequest("DELETE", "/browser/session", "", browser.Session))
	events.finished()
	browser = f.openSession(t)
	key, _ := credentialHash(browser.Session)
	f.api.browser.mu.Lock()
	f.api.browser.active[key].expires = time.Now().Add(500 * time.Millisecond)
	f.api.browser.mu.Unlock()
	expiring := openCapture(t, f, browserRequest("GET", "/events/stream", "", browser.Session), 128)
	expiring.expect("ready", 0)
	expiring.finished()
	wantCode(t, f, 401, browserRequest("GET", "/events/stream", "", browser.Session))
	f.api.StopStreams()
	for _, stream := range streams {
		stream.finished()
	}
	f.expect(t, 503, "GET", "/events/stream", "", "", "")
}

func TestSlowStreamDoesNotBlockPublisher(t *testing.T) {
	f := newAPIFixture(t)
	reader := openCapture(t, f, createRequest("GET", "/events/stream", "", "", ""), 1)
	reader.expect("ready", 0)
	wrote := make(chan struct{})
	go func() {
		for range 2 * telemetry.EventCapacity {
			f.api.recorder.Record(telemetry.Event{ID: f.api.recorder.Start()})
		}
		close(wrote)
	}()
	select {
	case <-wrote:
	case <-time.After(time.Second):
		t.Fatal("stream blocked publishers")
	}
	if f.api.recent.Window().Dropped != telemetry.EventCapacity {
		t.Fatal("retention accounting changed")
	}
	// Navigation away and TCP slowness are different cases. Leave the client
	// connected and unread until the writer's per-frame deadline releases it.
	reader.finished()
	if len(f.api.streams) != 0 {
		t.Fatal("timed-out subscriber retained a slot")
	}
}

func FuzzEventCursor(f *testing.F) {
	for _, value := range []string{"", strings.Repeat("a", 32) + ":0", strings.Repeat("a", 32) + ":01", strings.Repeat("a", 32) + ":18446744073709551615", strings.Repeat("a", 32) + ":18446744073709551616"} {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, value string) {
		cur, ok := parseCursor(value)
		if ok && value != cur.process+":"+strconv.FormatUint(cur.sequence, 10) {
			t.Fatal("accepted noncanonical cursor")
		}
	})
}
