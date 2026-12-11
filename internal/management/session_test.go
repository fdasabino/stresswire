package management

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func browserRequest(method, path, body, token string) *http.Request {
	r := createRequest(method, path, body, "application/json", "")
	r.Header.Del("Authorization")
	if token != "" {
		r.Header.Set("Authorization", browserScheme+" "+token)
	}
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set(browserHeader, "1")
	if method != http.MethodGet && method != http.MethodHead {
		r.Header.Set("Origin", "http://"+apiTestHost)
	}
	return r
}

func decodeCredential(t *testing.T, w *httptest.ResponseRecorder) browserCredential {
	t.Helper()
	var response struct {
		Data browserCredential `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response.Data
}

func (f apiFixture) issue(t *testing.T) browserCredential {
	t.Helper()
	w := f.expect(t, http.StatusCreated, http.MethodPost, "/browser/bootstrap", "", "", "")
	cred := decodeCredential(t, w)
	if len(cred.Code) != 43 || cred.Session != "" || cred.Expires.IsZero() {
		t.Fatal("invalid issued credential shape")
	}
	return cred
}

func (f apiFixture) openSession(t *testing.T) browserCredential {
	t.Helper()
	w := f.serve(browserRequest(http.MethodPost, "/browser/session", fmt.Sprintf(`{"code":%q}`, f.issue(t).Code), ""))
	if w.Code != http.StatusCreated {
		t.Fatalf("session exchange returned %d: %s", w.Code, w.Body)
	}
	cred := decodeCredential(t, w)
	if len(cred.Session) != 43 || cred.Code != "" || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("unexpected browser session response")
	}
	return cred
}

func wantCode(t *testing.T, f apiFixture, want int, r *http.Request) {
	t.Helper()
	w := f.serve(r)
	if w.Code != want {
		t.Fatalf("%s %s: got status %d, want %d", r.Method, r.URL.Path, w.Code, want)
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "" || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("unexpected CORS or cookie header")
	}
}

func TestBrowserSessionLifecycle(t *testing.T) {
	f := newAPIFixture(t)
	now := time.Now().UTC()
	f.api.browser.now = func() time.Time { return now }
	previous, next := f.issue(t), f.issue(t)
	if previous.Code == next.Code || !next.Expires.Equal(now.Add(bootstrapTTL)) {
		t.Fatal("bootstrap rotation or expiry failed")
	}
	redeem := func(code string) *http.Request {
		return browserRequest("POST", "/browser/session", fmt.Sprintf(`{"code":%q}`, code), "")
	}
	wantCode(t, f, 401, redeem(previous.Code))
	w := f.serve(redeem(next.Code))
	if w.Code != 201 {
		t.Fatalf("redeem returned %d", w.Code)
	}
	session := decodeCredential(t, w)
	if !session.Expires.Equal(now.Add(browserSessionTTL)) {
		t.Fatal("unexpected session expiry")
	}
	wantCode(t, f, 401, redeem(next.Code))
	wantCode(t, f, 200, browserRequest("GET", "/services", "", session.Session))
	wantCode(t, f, 403, browserRequest("POST", "/browser/bootstrap", "", session.Session))
	f.expect(t, 200, "GET", "/status", "", "", "")

	expiring := f.issue(t)
	now = now.Add(bootstrapTTL)
	wantCode(t, f, 401, redeem(expiring.Code))
	now = session.Expires
	wantCode(t, f, 401, browserRequest("GET", "/status", "", session.Session))

	active := f.openSession(t).Session
	wantCode(t, f, 204, browserRequest("DELETE", "/browser/session", "", active))
	wantCode(t, f, 401, browserRequest("GET", "/services", "", active))
	one, two := f.openSession(t).Session, f.openSession(t).Session
	pending := f.issue(t)
	wantCode(t, f, 204, createRequest("DELETE", "/browser/session", "", "", ""))
	wantCode(t, f, 401, browserRequest("GET", "/services", "", one))
	wantCode(t, f, 401, browserRequest("GET", "/services", "", two))
	wantCode(t, f, 401, redeem(pending.Code))
	for _, secret := range []string{previous.Code, one, session.Session, apiTestToken} {
		if strings.Contains(f.logs.String(), secret) {
			t.Fatal("management log retained a credential")
		}
	}
}

func TestBrowserSameOriginAndCSRFPolicy(t *testing.T) {
	f := newAPIFixture(t)
	session := f.openSession(t).Session
	for _, test := range []struct {
		name   string
		modify func(*http.Request)
	}{
		{"missing Origin", func(r *http.Request) { r.Header.Del("Origin") }},
		{"null Origin", func(r *http.Request) { r.Header.Set("Origin", "null") }},
		{"different port", func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:8081") }},
		{"duplicate Origin", func(r *http.Request) { r.Header.Add("Origin", "http://"+apiTestHost) }},
		{"cross-site metadata", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }},
		{"same-site metadata", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") }},
		{"no fetch metadata", func(r *http.Request) { r.Header.Del("Sec-Fetch-Site") }},
		{"duplicate metadata", func(r *http.Request) { r.Header.Add("Sec-Fetch-Site", "cross-site") }},
		{"missing browser marker", func(r *http.Request) { r.Header.Del(browserHeader) }},
		{"duplicate marker", func(r *http.Request) { r.Header.Add(browserHeader, "1") }},
		{"rebound Host", func(r *http.Request) { r.Host = "preview.example.test:8082" }},
		{"other loopback alias", func(r *http.Request) { r.Host = "localhost:8082" }},
		{"non-loopback peer", func(r *http.Request) { r.RemoteAddr = "192.0.2.3:1234"; r.Header.Set("X-Forwarded-For", "127.0.0.1") }},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := browserRequest("POST", "/services", testService, session)
			r.Header.Set("If-Match", etag(1))
			test.modify(r)
			wantCode(t, f, 403, r)
		})
	}
	preflight := browserRequest(http.MethodOptions, "/services", "", "")
	preflight.Header.Set("Origin", "http://preview.example.test")
	preflight.Header.Set("Access-Control-Request-Method", http.MethodPost)
	wantCode(t, f, 403, preflight)
	wrongRead := browserRequest("GET", "/services", "", session)
	wrongRead.Header.Set("Origin", "http://127.0.0.1:9999")
	wantCode(t, f, 403, wrongRead)
	cookie := browserRequest("GET", "/services", "", "")
	cookie.Header.Set("Cookie", "stresswire_session="+session)
	wantCode(t, f, 403, cookie)

	pending := f.issue(t)
	form := browserRequest("POST", "/browser/session", "code="+pending.Code, "")
	form.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	wantCode(t, f, 415, form)
	oversize := browserRequest("POST", "/browser/session", strings.Repeat("x", 1025), "")
	wantCode(t, f, 413, oversize)
	wrongCodeDelivery := browserRequest("POST", "/browser/session?code="+pending.Code, "", "")
	wantCode(t, f, 400, wrongCodeDelivery)
	mixed := browserRequest("POST", "/browser/session", fmt.Sprintf(`{"code":%q}`, pending.Code), "")
	mixed.Header.Set("Authorization", "Bearer "+apiTestToken)
	wantCode(t, f, 400, mixed)

	r := browserRequest("POST", "/services", testService, session)
	r.Header.Set("If-Match", etag(1))
	wantCode(t, f, http.StatusCreated, r)
	stale := browserRequest("POST", "/services", testService, session)
	stale.Header.Set("If-Match", etag(1))
	wantCode(t, f, 412, stale)
}

func TestBrowserSessionBoundsAndSingleUse(t *testing.T) {
	f := newAPIFixture(t)
	session := f.openSession(t)
	for range maxBrowserSessions - 1 {
		f.openSession(t)
	}
	code := f.issue(t).Code
	redeem := func() *http.Request {
		return browserRequest("POST", "/browser/session", fmt.Sprintf(`{"code":%q}`, code), "")
	}
	wantCode(t, f, 503, redeem())
	wantCode(t, f, 204, browserRequest("DELETE", "/browser/session", "", session.Session))
	var workers sync.WaitGroup
	results := make(chan int, 8)
	for range cap(results) {
		workers.Go(func() { results <- f.serve(redeem()).Code })
	}
	workers.Wait()
	close(results)
	count := make(map[int]int)
	for status := range results {
		count[status]++
	}
	if count[http.StatusCreated] != 1 || count[http.StatusUnauthorized] != 7 {
		t.Fatalf("one-time redemption outcomes: %v", count)
	}
	if len(f.api.browser.active) != maxBrowserSessions {
		t.Fatal("session bound not enforced")
	}
}

func readContract(t *testing.T) schemaMap {
	t.Helper()
	buf, err := os.ReadFile("../../docs/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract schemaMap
	if err := json.Unmarshal(buf, &contract); err != nil {
		t.Fatal(err)
	}
	return contract
}

func TestBrowserOpenAPIContract(t *testing.T) {
	contract := readContract(t)
	f := newAPIFixture(t)
	paths := contract["paths"].(schemaMap)
	check := func(path, method, code string, w *httptest.ResponseRecorder) {
		t.Helper()
		spec := paths[path].(schemaMap)[method].(schemaMap)["responses"].(schemaMap)[code].(schemaMap)
		checkResponse(t, contract, resolve(contract, spec), w.Result().Header, w.Body.String())
	}
	issue := f.expect(t, 201, "POST", "/browser/bootstrap", "", "", "")
	check("/browser/bootstrap", "post", "201", issue)
	code := decodeCredential(t, issue).Code
	exchange := f.serve(browserRequest("POST", "/browser/session", fmt.Sprintf(`{"code":%q}`, code), ""))
	check("/browser/session", "post", "201", exchange)
	session := decodeCredential(t, exchange).Session
	w := f.serve(browserRequest("DELETE", "/browser/session", "", session))
	spec := paths["/browser/session"].(schemaMap)["delete"].(schemaMap)["responses"].(schemaMap)
	if _, ok := spec["204"]; !ok || w.Code != 204 || w.Body.Len() != 0 {
		t.Fatal("revocation disagrees with the no-content contract")
	}
}

func FuzzBrowserCredential(f *testing.F) {
	for _, value := range []string{"", strings.Repeat("A", 43), strings.Repeat("!", 43), strings.Repeat("a", 44)} {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, value string) {
		_, valid := credentialHash(value)
		if valid && len(value) != 43 {
			t.Fatal("credential of invalid length accepted")
		}
	})
}
