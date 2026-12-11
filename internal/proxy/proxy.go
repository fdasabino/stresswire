package proxy

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/faults"
	"github.com/fdasabino/stresswire/internal/security"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

type route struct {
	service config.Service
	proxy   *httputil.ReverseProxy
}

// Snapshot owns compiled routes for one configuration revision.
type Snapshot struct {
	routes   []route
	revision uint64
}

type Handler struct {
	snapshot  atomic.Pointer[Snapshot]
	scope     atomic.Pointer[Scope]
	transport *http.Transport
	slots     chan struct{}
	buffers   responseBuffers
	recorder  *telemetry.Recorder
}

func New(cfg config.Config, recorder *telemetry.Recorder) *Handler {
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:      true,
		DisableCompression:     true,
		MaxIdleConns:           128,
		MaxIdleConnsPerHost:    16,
		MaxConnsPerHost:        64,
		IdleConnTimeout:        90 * time.Second,
		TLSHandshakeTimeout:    10 * time.Second,
		ExpectContinueTimeout:  time.Second,
		MaxResponseHeaderBytes: 64 << 10,
	}
	h := &Handler{
		transport: transport,
		slots:     make(chan struct{}, cfg.Server.MaxConcurrentRequests),
		buffers:   make(responseBuffers, min(64, cfg.Server.MaxConcurrentRequests)),
		recorder:  recorder,
	}
	h.Publish(h.Prepare(cfg, 0))
	return h
}

// Prepare builds a complete snapshot without modifying live traffic.
func (h *Handler) Prepare(cfg config.Config, revision uint64) *Snapshot {
	snapshot := &Snapshot{routes: make([]route, 0, len(cfg.Services)), revision: revision}
	for _, service := range cfg.Services {
		snapshot.routes = append(snapshot.routes, route{service, reverseProxy(service, h.transport, h.buffers)})
	}
	sort.Slice(snapshot.routes, func(i, j int) bool {
		return len(snapshot.routes[i].service.Route) > len(snapshot.routes[j].service.Route)
	})
	return snapshot
}

func (h *Handler) Publish(snapshot *Snapshot) {
	h.snapshot.Store(snapshot)
}

func (h *Handler) CloseIdleConnections() {
	h.transport.CloseIdleConnections()
}

func (s *Snapshot) resolve(path string) (*route, string) {
	for i := range s.routes {
		current := &s.routes[i]
		prefix := current.service.Route
		if prefix == "/" {
			return current, path
		}
		if path == prefix {
			return current, "/"
		}
		if strings.HasPrefix(path, prefix) && path[len(prefix)] == '/' {
			return current, path[len(prefix):]
		}
	}
	return nil, ""
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	snapshot := h.snapshot.Load()
	var observation *Scope
	var faultAt time.Time
	values := r.Header.Values(ContextHeader)
	if len(values) != 0 {
		if scope := h.scope.Load(); scope != nil && scope.begin(values) {
			observation = scope
			snapshot = scope.snapshot
		}
	}
	state := requestState{event: telemetry.Event{
		Revision: snapshot.revision,
		ID:       h.recorder.Start(),
		Started:  time.Now(),
		Method:   telemetry.SafeMethod(r.Method),
		Path:     telemetry.SafePath(""),
	}}
	response := &statusWriter{ResponseWriter: w}
	defer func() {
		state.finish(response, r.Context())
		if observation != nil {
			observation.complete(Observation{Request: state.event, FaultAt: faultAt, UpstreamResponded: state.upstreamStatus != 0})
		}
		h.recorder.Record(state.event)
	}()
	if len(values) != 0 && observation == nil {
		state.event.Outcome = telemetry.Rejected
		http.Error(response, "Invalid test context", http.StatusForbidden)
		return
	}

	if !security.ValidRequestTarget(r) {
		state.event.Outcome = telemetry.Rejected
		http.Error(response, "Unsupported request target", http.StatusBadRequest)
		return
	}
	current, path := snapshot.resolve(r.URL.Path)
	if current == nil {
		state.event.Outcome = telemetry.Unrouted
		http.NotFound(response, r)
		return
	}
	state.event.Service = current.service.Name
	state.event.Path = telemetry.SafePath(current.service.Route)

	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		state.event.Outcome = telemetry.Overloaded
		http.Error(response, "Proxy concurrency limit reached", http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), current.service.Timeout)
	defer cancel()
	if observation != nil {
		stop := context.AfterFunc(observation.ctx, cancel)
		defer stop()
	}
	state.ctx = ctx
	if ctx.Err() != nil {
		return
	}
	if scenario := current.service.Scenario; scenario != nil {
		state.event.Scenario = scenario.Name
		if fault, inject := scenario.Select(r.Method, path); inject {
			state.event.Fault = fault.Type
			if observation != nil {
				faultAt = time.Now()
			}
			if fault.Type != faults.Latency {
				state.event.Outcome = telemetry.Injected
				if err := fault.WriteResponse(response, r.Method); err != nil {
					state.event.Outcome = telemetry.Interrupted
				}
				return
			}
			if err := fault.Wait(ctx); err != nil {
				writeContextError(response, err)
				return
			}
		}
	}

	stop := interruptUpload(ctx, response, r)
	defer stop()
	scoped := r.WithContext(context.WithValue(ctx, requestStateKey{}, &state))
	target := *r.URL
	target.Path = path
	target.RawPath = ""
	if r.URL.RawPath != "" && path != "/" {
		target.RawPath = escapedSuffix(r.URL.EscapedPath(), len(r.URL.Path)-len(path))
	}
	scoped.URL = &target
	current.proxy.ServeHTTP(response, scoped)
}

// escapedSuffix removes a prefix counted in decoded bytes.
func escapedSuffix(escaped string, decodedPrefix int) string {
	for i := 0; i < decodedPrefix; i++ {
		step := 1
		if escaped[0] == '%' {
			step = 3
		}
		escaped = escaped[step:]
	}
	return escaped
}

// A blocked incoming upload may be sitting in the server's socket read while
// the transport is cancelling. Interrupt that read without extending server timeouts.
func interruptUpload(ctx context.Context, w http.ResponseWriter, r *http.Request) func() {
	if r.Body == nil || r.Body == http.NoBody {
		return func() {}
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(done)
		// In-memory ResponseWriters can omit socket deadlines. Server read
		// timeouts still bound this operation on real HTTP connections.
		_ = http.NewResponseController(w).SetReadDeadline(time.Now())
	})
	return func() {
		if !stop() {
			<-done
		}
	}
}

func reverseProxy(service config.Service, transport *http.Transport, buffers responseBuffers) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&service.Upstream)
			r.Out.URL.RawQuery = r.In.URL.RawQuery
			stripPrivateMetadata(r.Out.Header)
			stripPrivateMetadata(r.Out.Trailer)
		},
		Transport:  observedTransport{transport},
		BufferPool: buffers,
		// The package logs raw copy errors. The request outcome below reports
		// their classification without including untrusted transport text.
		ErrorLog: log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			state := r.Context().Value(requestStateKey{}).(*requestState)
			state.transportError = err
			if r.Context().Err() != nil {
				writeContextError(w, r.Context().Err())
				return
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				http.Error(w, "Upstream timed out", http.StatusGatewayTimeout)
				return
			}
			http.Error(w, "Upstream unavailable", http.StatusBadGateway)
		},
	}
}

func stripPrivateMetadata(fields http.Header) {
	const prefix = "X-Forwarded-"
	for name := range fields {
		if strings.EqualFold(name, ContextHeader) || strings.EqualFold(name, "Forwarded") ||
			strings.EqualFold(name, "X-Real-IP") ||
			len(name) >= len(prefix) && strings.EqualFold(name[:len(prefix)], prefix) {
			delete(fields, name)
		}
	}
}

func writeContextError(w http.ResponseWriter, err error) {
	if errors.Is(err, context.DeadlineExceeded) {
		http.Error(w, "Service deadline exceeded", http.StatusGatewayTimeout)
	}
}
