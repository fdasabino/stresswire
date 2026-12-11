package faults

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func ptr[T any](value T) *T { return &value }

func TestSyntheticResponses(t *testing.T) {
	for _, tc := range []struct {
		def         Definition
		status      int
		contentType string
		body        string
		retry       string
	}{
		{Definition{Type: HTTPError, Status: ptr(503)}, 503, "text/plain; charset=utf-8", "Service Unavailable\n", ""},
		{Definition{Type: RateLimit, RetryAfter: ptr(0)}, 429, "text/plain; charset=utf-8", "Too Many Requests\n", "0"},
		{Definition{Type: MalformedJSON}, 200, "application/json", `{"incomplete":`, ""},
		{Definition{Type: ResponseReplacement, Status: ptr(202), Body: ptr("sample"), ContentType: ptr("text/csv")}, 202, "text/csv", "sample", ""},
		{Definition{Type: ResponseReplacement, Status: ptr(204)}, 204, "text/plain; charset=utf-8", "", ""},
	} {
		fault, err := Compile(tc.def)
		if err != nil {
			t.Fatal(err)
		}
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			r := httptest.NewRecorder()
			if err := fault.WriteResponse(r, method); err != nil {
				t.Fatal(err)
			}
			body := tc.body
			if method == http.MethodHead {
				body = ""
			}
			if r.Code != tc.status || r.Header().Get("Content-Type") != tc.contentType ||
				r.Header().Get("Retry-After") != tc.retry || r.Body.String() != body {
				t.Errorf("%s %s got %d %v %q", tc.def.Type, method, r.Code, r.Header(), r.Body.String())
			}
			if fault.Type == MalformedJSON && json.Valid(r.Body.Bytes()) {
				t.Fatal("JSON was valid")
			}
		}
	}
}

func TestLatencyCancellation(t *testing.T) {
	fault, err := Compile(Definition{Type: Latency, Duration: ptr(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := fault.Wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", err)
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Millisecond)
	defer stop()
	if err := fault.Wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want deadline", err)
	}
}
