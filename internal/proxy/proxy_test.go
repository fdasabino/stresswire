package proxy

import (
	"strings"
	"testing"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/telemetry"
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
