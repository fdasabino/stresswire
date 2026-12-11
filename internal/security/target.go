package security

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// Upstream validates a configured destination without resolving it at startup.
func Upstream(raw string) (*url.URL, error) {
	target, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("must be a valid absolute URL")
	}
	if (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" || target.Opaque != "" {
		return nil, fmt.Errorf("must be an absolute http or https URL with a host")
	}
	if target.User != nil || target.ForceQuery || target.RawQuery != "" || strings.Contains(raw, "#") {
		return nil, fmt.Errorf("must omit credentials, query and fragment")
	}
	if !validHost(target.Host, target.Hostname(), target.Port()) {
		return nil, fmt.Errorf("must have a valid DNS name or IP address and an optional port from 1 to 65535")
	}
	if target.Path != "" && !SafePath(target.Path, target.EscapedPath()) {
		return nil, fmt.Errorf("must have a safe absolute base path")
	}
	return target, nil
}

func validHost(authority, host, port string) bool {
	if (port != "" && !ValidPort(port)) || strings.HasSuffix(authority, ":") {
		return false
	}
	ip, err := netip.ParseAddr(host)
	if strings.HasPrefix(authority, "[") {
		return err == nil && ip.Is6() && ip.Zone() == ""
	}
	if err == nil {
		return ip.Is4()
	}
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func ValidPort(port string) bool {
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n > 0
}

func ListenAddress(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || !ValidPort(port) {
		return false
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == ""
}

// SafePath rejects path forms commonly interpreted differently by HTTP servers.
func SafePath(path, escaped string) bool {
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "//") || strings.Contains(strings.ToLower(escaped), "%2f") {
		return false
	}
	for _, c := range path {
		if c == '\\' || c < ' ' || c == 127 {
			return false
		}
	}
	for segment := range strings.SplitSeq(path, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// ValidRequestTarget limits requests to origin form and ordinary HTTP exchanges.
func ValidRequestTarget(r *http.Request) bool {
	if r.Method == http.MethodConnect || r.Header.Get("Upgrade") != "" {
		return false
	}
	for _, connection := range r.Header.Values("Connection") {
		for token := range strings.SplitSeq(connection, ",") {
			if strings.EqualFold(strings.TrimSpace(token), "upgrade") {
				return false
			}
		}
	}
	if r.URL.Scheme != "" || r.URL.Host != "" || r.URL.Opaque != "" ||
		!strings.HasPrefix(r.RequestURI, "/") || !SafePath(r.URL.Path, r.URL.EscapedPath()) {
		return false
	}
	// The validated raw query can be forwarded without normalising encoding or ordering.
	for i := 0; i < len(r.URL.RawQuery); i++ {
		switch r.URL.RawQuery[i] {
		case ';':
			return false
		case '%':
			if i+2 >= len(r.URL.RawQuery) || !hexDigit(r.URL.RawQuery[i+1]) || !hexDigit(r.URL.RawQuery[i+2]) {
				return false
			}
			i += 2
		}
	}
	return true
}

func hexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
