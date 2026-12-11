package security

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestUpstream(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1:8080", "https://[::1]:443/base", "http://localhost", "https://api.example.test./v1"} {
		if _, err := Upstream(raw); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	for _, raw := range []string{"file:///tmp/test", "http://name:password@localhost", "https://api.test?",
		"https://api.test/#", "http://", "http://name:0", "http://[local]", "http://localhost:",
		"http://localhost/a%2Fb", "http://localhost/../test", "http://-test", "http://localhost:65536"} {
		if _, err := Upstream(raw); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestRequestTarget(t *testing.T) {
	for _, tc := range []struct {
		method, target string
		want           bool
	}{
		{"GET", "/a%20b?k=a%3Bb&k=%2f", true},
		{"GET", "/deposit?", true},
		{"GET", "http://external.test/a", false},
		{"CONNECT", "external.test:80", false},
		{"OPTIONS", "*", false},
		{"GET", "/a/%2e%2e/b", false},
		{"GET", "/a%2fb", false},
		{"GET", "/a%5Cb", false},
		{"GET", "/a//b", false},
		{"GET", "/a%00b", false},
		{"GET", "/?malformed=%zx", false},
		{"GET", "/?blocked=one;two", false},
	} {
		target, err := url.Parse(tc.target)
		if err != nil {
			t.Fatal(err)
		}
		request := &http.Request{Method: tc.method, URL: target, RequestURI: tc.target}
		if got := ValidRequestTarget(request); got != tc.want {
			t.Errorf("%s %s = %v, want %v", tc.method, tc.target, got, tc.want)
		}
	}
}

func FuzzRequestTarget(f *testing.F) {
	f.Add("/a?x=1", "GET")
	f.Add("/x/%2e%2e/secret", "GET")
	f.Add("http://api.test/", "GET")
	f.Add("/a", "CONNECT")
	f.Fuzz(func(t *testing.T, raw, method string) {
		target, err := url.ParseRequestURI(raw)
		if err != nil {
			return
		}
		r := &http.Request{Method: method, URL: target, RequestURI: raw}
		if ValidRequestTarget(r) && (method == http.MethodConnect || target.IsAbs() ||
			target.Host != "" || !strings.HasPrefix(target.Path, "/")) {
			t.Fatalf("accepted non-origin request: %q %q", method, raw)
		}
	})
}
