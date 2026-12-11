package management

import (
	"net/http"
	"net/http/httptest"
	"regexp"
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
	html := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(html, "<title>Stresswire</title>") ||
		w.Header().Get("Content-Security-Policy") != appCSP || w.Header().Get("Cache-Control") != "no-store" ||
		w.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("app navigation response: %d %v", w.Code, w.Header())
	}
	if redirect := f.serve(appRequest("GET", "/app")); redirect.Code != 308 || redirect.Header().Get("Location") != "/app/" {
		t.Fatalf("app root redirect: %d %v", redirect.Code, redirect.Header())
	}
	references := regexp.MustCompile(`(?:src|href)="(/app/assets/[^"]+)"`).FindAllStringSubmatch(html, -1)
	if len(references) != 2 || !strings.Contains(html, `type="module"`) {
		t.Fatal("expected external module and style references in the app shell")
	}
	for name, asset := range appAssets {
		assetPath := "/app/" + name
		get := appRequest("GET", assetPath)
		get.Header.Set("Sec-Fetch-Site", "same-origin")
		w := f.serve(get)
		if w.Code != 200 || w.Header().Get("Content-Type") != asset.contentType ||
			w.Header().Get("Cache-Control") != immutableAssetCache || w.Header().Get("ETag") == "" ||
			strings.Contains(w.Body.String(), apiTestToken) {
			t.Fatalf("unsafe or unavailable app asset %s: %d %v", name, w.Code, w.Header())
		}
		wantCode(t, f, 200, appRequest("HEAD", assetPath))
		cached := appRequest("GET", assetPath)
		cached.Header.Set("If-None-Match", w.Header().Get("ETag"))
		wantCode(t, f, 304, cached)
	}
	licenses := f.serve(appRequest("GET", "/app/licenses.md"))
	if licenses.Code != 200 || licenses.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
		!strings.Contains(licenses.Body.String(), "SIL Open Font License") ||
		!strings.Contains(licenses.Body.String(), "MIT License") {
		t.Fatal("embedded third-party notices unavailable")
	}
	for _, ref := range references {
		wantCode(t, f, 200, appRequest("GET", ref[1]))
	}
	for _, test := range []struct {
		method, path string
		code         int
	}{
		{"GET", "/app/manifest.json", 404}, {"GET", "/app/assets/harness.js", 404},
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
