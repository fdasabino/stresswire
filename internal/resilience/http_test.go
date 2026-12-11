package resilience

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestApplicationTransportDoesNotRedirectOrTrustUnverifiedTLS(t *testing.T) {
	var contacted atomic.Int32
	untrusted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		contacted.Add(1)
		w.WriteHeader(200)
	}))
	defer untrusted.Close()
	application := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/safe/large" {
			_, _ = io.WriteString(w, strings.Repeat("x", maxBody+10))
			return
		}
		http.Redirect(w, r, untrusted.URL, http.StatusFound)
	}))
	defer application.Close()
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		contacted.Add(1)
		w.WriteHeader(200)
	}))
	defer tlsServer.Close()
	appURL, err := url.Parse(application.URL + "/safe")
	if err != nil {
		t.Fatal(err)
	}
	tlsURL, err := url.Parse(tlsServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTP_PROXY", untrusted.URL)
	t.Setenv("HTTPS_PROXY", untrusted.URL)
	runner := NewRunner(t.Context(), nil, nil, nil, map[string]url.URL{"app": *appURL, "tls": *tlsURL}, nil, nil)
	step := Step{Kind: "request", Method: http.MethodGet, Path: "/redirect", Timeout: time.Second}
	result, err := runner.request(t.Context(), "app", step, "synthetic-context")
	if err != nil || result.status != http.StatusFound || contacted.Load() != 0 {
		t.Fatalf("redirect followed or wrong status: %d reached=%d %v", result.status, contacted.Load(), err)
	}
	step.Path = "/large"
	result, err = runner.request(t.Context(), "app", step, "synthetic-context")
	if err != nil || !result.bodyLimited || len(result.body) != 0 {
		t.Fatalf("unbounded body: limited=%v len=%d %v", result.bodyLimited, len(result.body), err)
	}
	if result, err := runner.request(t.Context(), "tls", step, "synthetic-context"); err == nil || result.status != 0 || contacted.Load() != 0 {
		t.Fatalf("accepted unverified TLS peer: %d reached=%d %v", result.status, contacted.Load(), err)
	}
}
