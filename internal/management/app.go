package management

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

const appRoot = "/app"

const appCSP = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'"
const immutableAssetCache = "public, max-age=31536000, immutable"

//go:embed ui/index.html ui/manifest.json ui/assets
var appBuild embed.FS

//go:embed ui/licenses.md
var appLicenses []byte

type appAsset struct {
	body        []byte
	contentType string
}

type manifestEntry struct {
	File   string   `json:"file"`
	CSS    []string `json:"css"`
	Assets []string `json:"assets"`
}

var appAssetName = regexp.MustCompile(`^assets/[A-Za-z0-9._-]+-[A-Za-z0-9_-]{8}\.(css|js|woff2?)$`)

var appHTML, appAssets = loadApp()

func loadApp() ([]byte, map[string]appAsset) {
	index, err := appBuild.ReadFile("ui/index.html")
	if err != nil {
		panic(fmt.Errorf("read embedded app shell: %w", err))
	}
	manifest, err := appBuild.ReadFile("ui/manifest.json")
	if err != nil {
		panic(fmt.Errorf("read embedded app manifest: %w", err))
	}
	entries := make(map[string]manifestEntry)
	if err := json.Unmarshal(manifest, &entries); err != nil {
		panic(fmt.Errorf("decode embedded app manifest: %w", err))
	}
	assets := make(map[string]appAsset)
	for _, entry := range entries {
		names := append([]string{entry.File}, entry.CSS...)
		for _, name := range append(names, entry.Assets...) {
			if _, loaded := assets[name]; loaded {
				continue
			}
			if !appAssetName.MatchString(name) {
				panic(fmt.Sprintf("embedded app asset lacks a supported hashed filename: %q", name))
			}
			body, err := appBuild.ReadFile("ui/" + name)
			if err != nil {
				panic(fmt.Errorf("read embedded app asset: %w", err))
			}
			var contentType string
			switch path.Ext(name) {
			case ".js":
				contentType = "text/javascript; charset=utf-8"
			case ".css":
				contentType = "text/css; charset=utf-8"
			case ".woff":
				contentType = "font/woff"
			case ".woff2":
				contentType = "font/woff2"
			}
			assets[name] = appAsset{body: body, contentType: contentType}
		}
	}
	return index, assets
}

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
	if r.URL.Path == appRoot {
		http.Redirect(w, r, appRoot+"/", http.StatusPermanentRedirect)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, appRoot+"/")
	if name == "licenses.md" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(appLicenses))
		return
	}
	if asset, ok := appAssets[name]; ok {
		w.Header().Set("Content-Type", asset.contentType)
		w.Header().Set("Cache-Control", immutableAssetCache)
		w.Header().Set("ETag", `"`+path.Base(name)+`"`)
		http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(asset.body))
		return
	}
	if name == "assets" || strings.HasPrefix(name, "assets/") || path.Ext(name) != "" {
		fail(w, http.StatusNotFound, "not_found", "application asset not found")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(appHTML))
}
