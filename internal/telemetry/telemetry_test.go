package telemetry

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestSafeFieldsAndCounters(t *testing.T) {
	var logs bytes.Buffer
	r := New(slog.New(slog.NewJSONHandler(&logs, nil)))
	r.Record(Event{
		ID: r.Start(), Started: time.Now(), Service: "example", Method: SafeMethod("sensitive-token"),
		Path: SafePath("/example"), Fault: "latency", Forwarded: true, Outcome: UpstreamFailure, UpstreamError: true,
	})
	r.Record(Event{ID: r.Start(), Started: time.Now(), Method: SafeMethod("GET"), Path: SafePath(""), Outcome: Cancelled})
	want := Counts{2, 1, 1, 1, 1}
	if got := r.Counts(); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for _, expected := range []string{`"method":"OTHER"`, `"path":"/example/[redacted]"`, `"fault":"latency"`, `"outcome":"upstream_error"`} {
		if !strings.Contains(logs.String(), expected) {
			t.Errorf("logs missing %s", expected)
		}
	}
	if strings.Contains(logs.String(), "sensitive-token") {
		t.Fatalf("method leaked in %s", logs.String())
	}
}
