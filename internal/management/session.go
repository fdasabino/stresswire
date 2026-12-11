package management

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"sync"
	"time"
)

const (
	browserBootstrapRoute = "/browser/bootstrap"
	browserSessionRoute   = "/browser/session"
	browserSessionPath    = prefix + browserSessionRoute
	browserScheme         = "StresswireSession"
	browserHeader         = "X-Stresswire-Browser"
	bootstrapTTL          = 2 * time.Minute
	browserSessionTTL     = 30 * time.Minute
	maxBrowserSessions    = 8
)

type browserSession struct {
	expires time.Time
	done    chan struct{}
}

type browserSessions struct {
	mu        sync.Mutex
	now       func() time.Time
	pending   [sha256.Size]byte
	pendingTo time.Time
	active    map[[sha256.Size]byte]*browserSession
}

func newBrowserSessions() browserSessions {
	return browserSessions{now: time.Now, active: make(map[[sha256.Size]byte]*browserSession)}
}

type browserCredential struct {
	Code    string    `json:"code,omitempty"`
	Session string    `json:"session,omitempty"`
	Expires time.Time `json:"expires_at"`
}

type authContextKey struct{}

type authorisation struct {
	operator bool
	session  *browserSession
}

func randomCredential() string {
	var secret [32]byte
	rand.Read(secret[:])
	return base64.RawURLEncoding.EncodeToString(secret[:])
}

func credentialHash(value string) ([sha256.Size]byte, bool) {
	var decoded [32]byte
	var hash [sha256.Size]byte
	if len(value) != base64.RawURLEncoding.EncodedLen(len(decoded)) {
		return hash, false
	}
	n, err := base64.RawURLEncoding.Strict().Decode(decoded[:], []byte(value))
	if err != nil || n != len(decoded) {
		return hash, false
	}
	return sha256.Sum256(decoded[:]), true
}

func (s *browserSessions) issueBootstrap() browserCredential {
	code := randomCredential()
	hash, _ := credentialHash(code)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = hash
	s.pendingTo = s.now().Add(bootstrapTTL)
	return browserCredential{Code: code, Expires: s.pendingTo.UTC()}
}

// redeem returns a credential and status. Capacity failures leave the pending
// code available so the operator can revoke a session and retry the exchange.
func (s *browserSessions) redeem(code string) (browserCredential, int) {
	hash, valid := credentialHash(code)
	if !valid {
		return browserCredential{}, http.StatusUnauthorized
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if !now.Before(s.pendingTo) || subtle.ConstantTimeCompare(hash[:], s.pending[:]) != 1 {
		return browserCredential{}, http.StatusUnauthorized
	}
	s.prune(now)
	if len(s.active) >= maxBrowserSessions {
		return browserCredential{}, http.StatusServiceUnavailable
	}
	token := randomCredential()
	key, _ := credentialHash(token)
	s.pending = [sha256.Size]byte{}
	s.pendingTo = time.Time{}
	session := &browserSession{expires: now.Add(browserSessionTTL), done: make(chan struct{})}
	s.active[key] = session
	return browserCredential{Session: token, Expires: session.expires.UTC()}, http.StatusCreated
}

func (s *browserSessions) find(token string) *browserSession {
	key, valid := credentialHash(token)
	if !valid {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(s.now())
	return s.active[key]
}

func (s *browserSessions) prune(now time.Time) {
	for key, session := range s.active {
		if !now.Before(session.expires) {
			close(session.done)
			delete(s.active, key)
		}
	}
}

// A nil session means an operator revoked all browser access and pending codes.
func (s *browserSessions) revoke(session *browserSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if session == nil {
		s.pending = [sha256.Size]byte{}
		s.pendingTo = time.Time{}
	}
	for key, active := range s.active {
		if session == nil || session == active {
			close(active.done)
			delete(s.active, key)
		}
	}
}

func (a *API) bootstrap(w http.ResponseWriter, r *http.Request) {
	auth := r.Context().Value(authContextKey{}).(authorisation)
	if !auth.operator {
		fail(w, http.StatusForbidden, "forbidden", "issuing bootstrap codes requires the operator bearer")
		return
	}
	data(w, http.StatusCreated, a.browser.issueBootstrap())
}

func (a *API) establishSession(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r, "application/json", 1024)
	if !ok {
		return
	}
	var request struct {
		Code string `json:"code"`
	}
	if !decodeObject(body, &request) {
		fail(w, http.StatusBadRequest, "invalid_json", "expected a JSON object with a bootstrap code")
		return
	}
	credential, status := a.browser.redeem(request.Code)
	switch status {
	case http.StatusCreated:
		data(w, status, credential)
	case http.StatusServiceUnavailable:
		fail(w, status, "session_capacity", "browser session limit reached")
	default:
		fail(w, status, "invalid_bootstrap", "bootstrap code is invalid or expired")
	}
}

func (a *API) revokeSession(w http.ResponseWriter, r *http.Request) {
	auth := r.Context().Value(authContextKey{}).(authorisation)
	a.browser.revoke(auth.session)
	w.WriteHeader(http.StatusNoContent)
}

func withAuthorisation(r *http.Request, auth authorisation) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), authContextKey{}, auth))
}
