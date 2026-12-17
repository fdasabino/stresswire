package banking

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fdasabino/stresswire/internal/proxy"
)

func TestSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name      string
		values    []string
		propagate bool
		wantToken string
		status    int
		retry     string
		want      snapshotResponse
	}{
		{"live", []string{"synthetic"}, true, "synthetic", 200, "", snapshotResponse{"live", 42, "", 0}},
		{"duplicate", []string{"a", "b"}, true, "", 200, "", snapshotResponse{"live", 42, "", 0}},
		{"control", []string{"synthetic"}, false, "", 200, "", snapshotResponse{"live", 42, "", 0}},
		{"unavailable", nil, true, "", 503, "", snapshotResponse{"fallback", 40, "unavailable", 0}},
		{"other failure", nil, true, "", 502, "", snapshotResponse{"fallback", 40, "bank_error", 0}},
		{"throttled", nil, true, "", 429, "7", snapshotResponse{"fallback", 40, "rate_limited", 7}},
		{"missing delay", nil, true, "", 429, "", snapshotResponse{"fallback", 40, "bank_error", 0}},
		{"invalid delay", nil, true, "", 429, "invalid", snapshotResponse{"fallback", 40, "bank_error", 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bank := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(proxy.ContextHeader) != tc.wantToken || len(r.Header.Values(proxy.ContextHeader)) > 1 {
					t.Error("unexpected context forwarding")
				}
				if tc.retry != "" {
					w.Header().Set("Retry-After", tc.retry)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{"balance":42}`))
			}))
			defer bank.Close()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/snapshot", nil)
			for _, value := range tc.values {
				req.Header.Add(proxy.ContextHeader, value)
			}
			out := httptest.NewRecorder()
			snapshot(bank.Client(), bank.URL, tc.propagate)(out, req)
			var got snapshotResponse
			if err := json.Unmarshal(out.Body.Bytes(), &got); err != nil || got != tc.want || out.Code != 200 {
				t.Fatalf("snapshot = %+v, status %d, error %v", got, out.Code, err)
			}
		})
	}
}

func TestSnapshotCancellationIsNotDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := fetchSnapshot(&http.Client{Transport: &http.Transport{}}, req); got.Reason != "bank_error" {
		t.Fatalf("cancelled request reported %q", got.Reason)
	}
}
