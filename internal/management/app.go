package management

import (
	"bytes"
	_ "embed"
	"net/http"
	"path"
	"strings"
	"time"
)

const appRoot = "/app"

const appCSP = "default-src 'none'; script-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'"

//go:embed ui/index.html
var appHTML []byte

//go:embed ui/harness.js
var harnessJS []byte

func (a *API) serveApp(w http.ResponseWriter, r *http.Request) {
	site := r.Header.Values("Sec-Fetch-Site")
	if !exactHeader(r, "Origin", "http://"+a.host, true) ||
		(len(site) != 0 && !exactHeader(r, "Sec-Fetch-Site", "none", false) && !exactHeader(r, "Sec-Fetch-Site", "same-origin", false)) {
		fail(w, http.StatusForbidden, "forbidden", "application assets require direct or same-origin access")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		fail(w, http.StatusMethodNotAllowed, "method_not_allowed", "application assets are read-only")
		return
	}
	w.Header().Set("Content-Security-Policy", appCSP)
	w.Header().Set("X-Frame-Options", "DENY")
	switch {
	case r.URL.Path == appRoot:
		http.Redirect(w, r, appRoot+"/", http.StatusPermanentRedirect)
	case r.URL.Path == appRoot+"/assets/harness.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		http.ServeContent(w, r, "harness.js", time.Time{}, bytes.NewReader(harnessJS))
	case !strings.HasPrefix(r.URL.Path, appRoot+"/assets/") && path.Ext(r.URL.Path) == "":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(appHTML))
	default:
		fail(w, http.StatusNotFound, "not_found", "application asset not found")
	}
}
