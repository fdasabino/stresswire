package management

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func appRequest(method, path string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	r.Host = apiTestHost
	r.RemoteAddr = "127.0.0.1:4567"
	return r
}

func TestEmbeddedAppBoundaries(t *testing.T) {
	f := newAPIFixture(t)
	nav := appRequest("GET", "/app/scenarios/demo")
	nav.Header.Set("Sec-Fetch-Site", "none")
	w := f.serve(nav)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Stresswire integration harness") ||
		w.Header().Get("Content-Security-Policy") != appCSP || w.Header().Get("Cache-Control") != "no-store" ||
		w.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("app navigation response: %d %v", w.Code, w.Header())
	}
	if redirect := f.serve(appRequest("GET", "/app")); redirect.Code != 308 || redirect.Header().Get("Location") != "/app/" {
		t.Fatalf("app root redirect: %d %v", redirect.Code, redirect.Header())
	}
	js := appRequest("GET", "/app/assets/harness.js")
	js.Header.Set("Sec-Fetch-Site", "same-origin")
	w = f.serve(js)
	if w.Code != 200 || w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" ||
		strings.Contains(w.Body.String(), apiTestToken) || strings.Contains(w.Body.String(), "localStorage") || strings.Contains(w.Body.String(), "sessionStorage") {
		t.Fatal("unsafe or unavailable app script")
	}
	for _, test := range []struct {
		method, path string
		code         int
	}{
		{"HEAD", "/app/assets/harness.js", 200}, {"GET", "/app/assets/missing.js", 404},
		{"GET", "/app/assets/extensionless", 404}, {"GET", "/app/../api/v1/services", 400},
		{"POST", "/app/", 405}, {"GET", "/api/v1/unknown", 401},
	} {
		wantCode(t, f, test.code, appRequest(test.method, test.path))
	}
	cross := appRequest("GET", "/app/")
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	wantCode(t, f, 403, cross)
	host := appRequest("GET", "/app/")
	host.Host = "different.example.test:8082"
	wantCode(t, f, 403, host)
}
