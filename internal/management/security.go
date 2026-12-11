package management

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"runtime"
	"strings"

	"github.com/fdasabino/stresswire/internal/security"
)

const tokenLength = 64

func LoopbackAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	return err == nil && security.ListenAddress(address) && isLoopback(host)
}

func isLoopback(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback() && !ip.Is4In6() && ip.Zone() == ""
}

// LoadOrCreateToken reads a private 256-bit bearer token or creates one without
// overwriting existing credentials. The credential itself never enters logs.
func LoadOrCreateToken(path string) (string, error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		var secret [tokenLength / 2]byte
		rand.Read(secret[:])
		token := hex.EncodeToString(secret[:])
		_, writeErr := io.WriteString(file, token+"\n")
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return "", fmt.Errorf("write management token file: %w", err)
		}
		return token, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return "", fmt.Errorf("create management token file: %w", err)
	}
	return ReadToken(path)
}

// ReadToken reads an existing operator token without creating credentials.
func ReadToken(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("inspect management token file: %w", err)
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0) {
		return "", errors.New("management token must be a private regular file (mode 0600)")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open management token file: %w", err)
	}
	opened, err := file.Stat()
	if err != nil {
		return "", errors.Join(fmt.Errorf("inspect opened management token file: %w", err), file.Close())
	}
	if !os.SameFile(info, opened) || !opened.Mode().IsRegular() ||
		(runtime.GOOS != "windows" && opened.Mode().Perm()&0o077 != 0) {
		return "", errors.Join(errors.New("management token changed while opening"), file.Close())
	}
	data, readErr := io.ReadAll(io.LimitReader(file, tokenLength+2))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return "", fmt.Errorf("read management token file: %w", err)
	}
	token := strings.TrimSuffix(string(data), "\n")
	if len(token) != tokenLength || strings.ToLower(token) != token {
		return "", errors.New("management token file must contain 64 lowercase hexadecimal characters")
	}
	if _, err := hex.DecodeString(token); err != nil {
		return "", errors.New("management token file must contain 64 lowercase hexadecimal characters")
	}
	return token, nil
}

func (a *API) checkPeer(w http.ResponseWriter, r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if r.Host != a.host || err != nil || !isLoopback(host) {
		fail(w, http.StatusForbidden, "forbidden", "management requires the exact loopback listener authority")
		return false
	}
	return true
}

func exactHeader(r *http.Request, name, value string, optional bool) bool {
	values := r.Header.Values(name)
	return (optional && len(values) == 0) || (len(values) == 1 && values[0] == value)
}

func (a *API) browserRequest(w http.ResponseWriter, r *http.Request) bool {
	safe := r.Method == http.MethodGet || r.Method == http.MethodHead
	if !exactHeader(r, "Sec-Fetch-Site", "same-origin", false) ||
		!exactHeader(r, "Origin", "http://"+a.host, safe) ||
		!exactHeader(r, browserHeader, "1", false) {
		fail(w, http.StatusForbidden, "forbidden", "browser management requests must originate from the application")
		return false
	}
	return true
}

func (a *API) authorise(w http.ResponseWriter, r *http.Request) (authorisation, bool) {
	values := r.Header.Values("Authorization")
	if r.Method == http.MethodPost && r.URL.Path == browserSessionPath {
		if len(values) != 0 {
			fail(w, http.StatusBadRequest, "invalid_authentication", "bootstrap redemption accepts only the code")
			return authorisation{}, false
		}
		return authorisation{}, a.browserRequest(w, r)
	}
	if len(values) == 1 {
		scheme, token, _ := strings.Cut(values[0], " ")
		if strings.EqualFold(scheme, browserScheme) {
			if !a.browserRequest(w, r) {
				return authorisation{}, false
			}
			if session := a.browser.find(token); session != nil {
				return authorisation{session: session}, true
			}
			fail(w, http.StatusUnauthorized, "invalid_session", "browser session is invalid or expired")
			return authorisation{}, false
		}
	}
	for header := range r.Header {
		if strings.EqualFold(header, "Origin") || strings.HasPrefix(strings.ToLower(header), "sec-fetch-") {
			fail(w, http.StatusForbidden, "forbidden", "CLI bearer requests cannot use browser headers")
			return authorisation{}, false
		}
	}
	if len(values) == 1 && len(a.token) == tokenLength {
		scheme, token, _ := strings.Cut(values[0], " ")
		if strings.EqualFold(scheme, "Bearer") && subtle.ConstantTimeCompare([]byte(token), []byte(a.token)) == 1 {
			return authorisation{operator: true}, true
		}
	}
	w.Header().Set("WWW-Authenticate", `Bearer realm="stresswire"`)
	fail(w, http.StatusUnauthorized, "unauthorised", "a valid management credential is required")
	return authorisation{}, false
}
