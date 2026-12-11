package proxy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

func TestRouteResolution(t *testing.T) {
	cfg, err := config.Parse(strings.NewReader(`services:
  - {name: short, route: /api, upstream: 'http://localhost'}
  - {name: long, route: /api/v2, upstream: 'http://localhost'}
  - {name: root, route: /, upstream: 'http://localhost'}
`))
	if err != nil {
		t.Fatal(err)
	}
	h := New(cfg, telemetry.New(nil))
	for _, tc := range []struct{ path, service, suffix string }{
		{"/api", "short", "/"},
		{"/api/", "short", "/"},
		{"/api/v2", "long", "/"},
		{"/api/v2/users", "long", "/users"},
		{"/api/v22/x", "short", "/v22/x"},
		{"/apix", "root", "/apix"},
	} {
		r, suffix := h.snapshot.Load().resolve(tc.path)
		if r == nil || r.service.Name != tc.service || suffix != tc.suffix {
			t.Errorf("unexpected resolution of %q: %v %s", tc.path, r, suffix)
		}
	}
	if got := escapedSuffix("/a%70i/sample%2ejson", 4); got != "/sample%2ejson" {
		t.Fatalf("escaped suffix = %q", got)
	}
}

func TestResponseBuffersReuseAndClear(t *testing.T) {
	pool := make(responseBuffers, 1)
	first, second := pool.Get(), pool.Get()
	if len(first) != responseBufferSize || &first[0] == &second[0] {
		t.Fatal("borrows must be independently owned")
	}
	for i := range first {
		first[i] = 0xff
	}
	pool.Put(first)
	pool.Put(second)
	if len(pool) != 1 {
		t.Fatal("idle buffer bound exceeded")
	}
	reused := pool.Get()
	if &reused[0] != &first[0] || !bytes.Equal(reused, make([]byte, responseBufferSize)) {
		t.Fatal("expected reusable buffer with all bytes cleared")
	}
}

func TestProxyPreservesOrdinaryTrailersWithoutPrivateMetadata(t *testing.T) {
	cfg, err := config.Parse(strings.NewReader("services: [{name: demo, route: /, upstream: 'http://localhost'}]"))
	if err != nil {
		t.Fatal(err)
	}
	proxy := New(cfg, telemetry.New(nil))
	proxy.snapshot.Load().routes[0].proxy.Transport = checkRoundTrip(func(request *http.Request) {
		for _, name := range []string{ContextHeader, "Forwarded", "X-Forwarded-Host", "X-Real-Ip"} {
			if _, present := request.Trailer[name]; present {
				t.Errorf("reserved trailer reached the transport: %s", name)
			}
		}
		if request.Trailer.Get("X-Synthetic-Checksum") != "fixture" {
			t.Error("ordinary trailer lost")
		}
	})
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("synthetic body"))
	request.Trailer = http.Header{
		ContextHeader: {"synthetic"}, "Forwarded": {"synthetic"}, "X-Forwarded-Host": {"synthetic"},
		"X-Real-Ip": {"synthetic"}, "X-Synthetic-Checksum": {"fixture"},
	}
	proxy.ServeHTTP(httptest.NewRecorder(), request)
}

type checkRoundTrip func(*http.Request)

func (check checkRoundTrip) RoundTrip(request *http.Request) (*http.Response, error) {
	check(request)
	return &http.Response{StatusCode: http.StatusNoContent, Header: make(http.Header), Body: http.NoBody}, nil
}
