package management

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/control"
	"github.com/stresswire/stresswire/internal/security"
	"github.com/stresswire/stresswire/internal/storage"
	"github.com/stresswire/stresswire/internal/telemetry"
)

const (
	apiVersion  = "v1"
	prefix      = "/api/" + apiVersion
	maxInFlight = 16
)

type API struct {
	mux         *http.ServeMux
	control     *control.Control
	recorder    *telemetry.Recorder
	recent      *telemetry.Recent
	logger      *slog.Logger
	started     time.Time
	processID   string
	browser     browserSessions
	streams     chan struct{}
	streamStop  chan struct{}
	stopStreams sync.Once
	heartbeat   time.Duration
	version     string
	host        string
	token       string
	slots       chan struct{}
}

func New(host, token string, controller *control.Control, recorder *telemetry.Recorder, recent *telemetry.Recent, logger *slog.Logger) *API {
	version := "devel"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = info.Main.Version
	}
	var process [16]byte
	rand.Read(process[:])
	a := &API{
		mux: http.NewServeMux(), control: controller, recorder: recorder, recent: recent,
		logger: logger, started: time.Now(), version: version, host: host, token: token,
		slots:     make(chan struct{}, maxInFlight),
		processID: hex.EncodeToString(process[:]),
		browser:   newBrowserSessions(),
		streams:   make(chan struct{}, maxEventStreams), streamStop: make(chan struct{}), heartbeat: heartbeatInterval,
	}
	a.mount("/health", get(a.health))
	a.mount("/status", get(a.status))
	a.mount("/version", get(a.getVersion))
	a.mount("/services", get(a.listServices), post(a.createService))
	a.mount("/services/{id}", get(a.getService), endpoint{"PUT", a.replaceService}, endpoint{"DELETE", a.deleteService})
	a.mount("/scenarios", get(a.listScenarios), post(a.createScenario))
	a.mount("/scenarios/{id}", get(a.getScenario), endpoint{"PUT", a.replaceScenario}, endpoint{"DELETE", a.deleteScenario})
	a.mount("/scenarios/{id}/activate", post(a.setScenarioEnabled(true)))
	a.mount("/scenarios/{id}/deactivate", post(a.setScenarioEnabled(false)))
	a.mount("/config", get(a.getConfig))
	a.mount("/config/revisions", get(a.revisions))
	a.mount("/config/validate", post(a.validate))
	a.mount("/config/import", post(a.importConfig))
	a.mount("/config/export", get(a.exportConfig))
	a.mount("/metrics", get(a.metrics))
	a.mount("/events", get(a.events))
	a.mount(browserBootstrapRoute, post(a.bootstrap))
	a.mount(browserSessionRoute, post(a.establishSession), endpoint{http.MethodDelete, a.revokeSession})
	a.mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusNotFound, "not_found", "management endpoint not found")
	})
	return a
}

type endpoint struct {
	method  string
	handler http.HandlerFunc
}

func get(handler http.HandlerFunc) endpoint  { return endpoint{http.MethodGet, handler} }
func post(handler http.HandlerFunc) endpoint { return endpoint{http.MethodPost, handler} }

func (a *API) mount(path string, endpoints ...endpoint) {
	methods := make([]string, 0, len(endpoints)+1)
	for _, e := range endpoints {
		a.mux.HandleFunc(e.method+" "+prefix+path, e.handler)
		methods = append(methods, e.method)
		if e.method == http.MethodGet {
			methods = append(methods, http.MethodHead)
		}
	}
	a.mux.HandleFunc(prefix+path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Allow", strings.Join(methods, ", "))
		fail(w, http.StatusMethodNotAllowed, "method_not_allowed", "method is not supported on this endpoint")
	})
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !a.checkPeer(w, r) {
		return
	}
	if !security.ValidRequestTarget(r) || r.URL.EscapedPath() != r.URL.Path {
		fail(w, http.StatusBadRequest, "invalid_target", "management requires a canonical origin-form request target")
		return
	}
	if r.URL.Path == appRoot || strings.HasPrefix(r.URL.Path, appRoot+"/") {
		a.serveApp(w, r)
		return
	}
	auth, ok := a.authorise(w, r)
	if !ok {
		return
	}
	r = withAuthorisation(r, auth)
	if r.URL.Path == streamPath {
		if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
			fail(w, http.StatusBadRequest, "unexpected_body", "this operation does not accept a request body")
			return
		}
		a.streamEvents(w, r)
		return
	}
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		fail(w, http.StatusServiceUnavailable, "busy", "management concurrency limit reached")
		return
	}
	_, pattern := a.mux.Handler(r)
	if _, path, ok := strings.Cut(pattern, " "); ok {
		pattern = path
	}
	if r.URL.RawQuery != "" {
		paged := pattern == prefix+"/services" || pattern == prefix+"/scenarios" ||
			pattern == prefix+"/config/revisions" || pattern == prefix+"/events" || pattern == prefix+"/test-runs"
		if !paged || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			fail(w, http.StatusBadRequest, "invalid_query", "this operation does not accept query parameters")
			return
		}
	}
	if !usesBody(r.Method, pattern) && (r.ContentLength != 0 || len(r.TransferEncoding) != 0) {
		fail(w, http.StatusBadRequest, "unexpected_body", "this operation does not accept a request body")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	a.mux.ServeHTTP(w, r.WithContext(ctx))
}

func usesBody(method, path string) bool {
	if method == http.MethodPut {
		return path == prefix+"/services/{id}" || path == prefix+"/scenarios/{id}" ||
			path == prefix+"/test-suites/{id}" || path == prefix+"/test-suites/{id}/tests/{test}"
	}
	if method == http.MethodPost {
		return path == prefix+"/services" || path == prefix+"/scenarios" || path == prefix+"/config/validate" || path == prefix+"/config/import" || path == browserSessionPath ||
			path == prefix+"/test-suites" || path == prefix+"/test-suites/{id}/tests" ||
			path == prefix+"/test-definitions/validate" || path == prefix+"/test-definitions/import"
	}
	return false
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func fail(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, struct {
		Error apiError `json:"error"`
	}{apiError{code, message}})
}

func data(w http.ResponseWriter, status int, value any) {
	writeJSON(w, status, struct {
		Data any `json:"data"`
	}{value})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value, config.JSONOptions())
	if err != nil {
		status = http.StatusInternalServerError
		body = []byte(`{"error":{"code":"internal_error","message":"could not encode response"}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// Once headers are sent, the peer owns recovery from a failed socket write.
	_, _ = w.Write(body)
}

func (a *API) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, storage.ErrRevision):
		w.Header().Set("ETag", etag(a.control.View().Revision.ID))
		fail(w, http.StatusPreconditionFailed, "stale_revision", "configuration revision has changed")
	case errors.Is(err, control.ErrConflict):
		fail(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, control.ErrNotFound):
		fail(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, control.ErrInvalid):
		fail(w, http.StatusUnprocessableEntity, "invalid_configuration", err.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		fail(w, http.StatusServiceUnavailable, "request_expired", "management request expired")
	default:
		if a.logger != nil {
			a.logger.Error("management operation failed", "code", "storage_failure")
		}
		fail(w, http.StatusServiceUnavailable, "storage_failure", "configuration storage is unavailable")
	}
}

func etag(revision uint64) string {
	return `"rev-` + strconv.FormatUint(revision, 10) + `"`
}

func expectedRevision(w http.ResponseWriter, r *http.Request) (uint64, bool) {
	values := r.Header.Values("If-Match")
	if len(values) == 0 {
		fail(w, http.StatusPreconditionRequired, "revision_required", "send the current configuration ETag in If-Match")
		return 0, false
	}
	if len(values) == 1 {
		text := strings.TrimSuffix(strings.TrimPrefix(values[0], `"rev-`), `"`)
		if rev, err := strconv.ParseUint(text, 10, 64); err == nil && rev > 0 && rev <= storage.MaxRevision && etag(rev) == values[0] {
			return rev, true
		}
	}
	fail(w, http.StatusBadRequest, "invalid_revision", "If-Match must contain one strong configuration ETag")
	return 0, false
}

func (a *API) health(w http.ResponseWriter, _ *http.Request) {
	data(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) status(w http.ResponseWriter, _ *http.Request) {
	rev := a.control.View().Revision
	w.Header().Set("ETag", etag(rev.ID))
	data(w, http.StatusOK, struct {
		Mode      string    `json:"mode"`
		Revision  uint64    `json:"revision"`
		Started   time.Time `json:"started_at"`
		ProcessID string    `json:"process_id"`
		Uptime    uint64    `json:"uptime_seconds"`
	}{"managed", rev.ID, a.started.UTC(), a.processID, uint64(time.Since(a.started) / time.Second)})
}

func (a *API) getVersion(w http.ResponseWriter, _ *http.Request) {
	data(w, http.StatusOK, map[string]string{"version": a.version, "api_version": apiVersion})
}

func (a *API) metrics(w http.ResponseWriter, _ *http.Request) {
	data(w, http.StatusOK, a.recorder.Counts())
}
