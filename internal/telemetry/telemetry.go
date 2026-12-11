package telemetry

import (
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/stresswire/stresswire/internal/faults"
)

type Outcome string

const (
	Forwarded       Outcome = "forwarded"
	Injected        Outcome = "injected"
	UpstreamFailure Outcome = "upstream_error"
	Deadline        Outcome = "deadline_exceeded"
	Cancelled       Outcome = "cancelled"
	Rejected        Outcome = "rejected"
	Unrouted        Outcome = "unrouted"
	Overloaded      Outcome = "overloaded"
	Interrupted     Outcome = "response_interrupted"
)

type Event struct {
	ID               uint64        `json:"request_id"`
	Revision         uint64        `json:"revision"`
	Service          string        `json:"service,omitempty"`
	Scenario         string        `json:"scenario,omitempty"`
	Method           string        `json:"method"`
	Path             string        `json:"path"`
	Status           int           `json:"status"`
	Started          time.Time     `json:"started_at"`
	Duration         time.Duration `json:"duration"`
	UpstreamDuration time.Duration `json:"upstream_duration"`
	Fault            faults.Type   `json:"fault,omitempty"`
	Outcome          Outcome       `json:"outcome"`
	Forwarded        bool          `json:"forwarded"`
	UpstreamError    bool          `json:"upstream_error"`
}

type Counts struct {
	TotalRequests     uint64 `json:"total_requests"`
	ForwardedRequests uint64 `json:"forwarded_requests"`
	InjectedFaults    uint64 `json:"injected_faults"`
	UpstreamErrors    uint64 `json:"upstream_errors"`
	CancelledRequests uint64 `json:"cancelled_requests"`
}

type Recorder struct {
	logger    *slog.Logger
	recent    *Recent
	total     atomic.Uint64
	forwarded atomic.Uint64
	injected  atomic.Uint64
	upstream  atomic.Uint64
	cancelled atomic.Uint64
}

func New(logger *slog.Logger) *Recorder {
	return &Recorder{logger: logger}
}

func NewWithEvents(logger *slog.Logger, recent *Recent) *Recorder {
	return &Recorder{logger: logger, recent: recent}
}

// Start issues a process-local request identifier. It is independent of caller input.
func (r *Recorder) Start() uint64 {
	return r.total.Add(1)
}

func (r *Recorder) Record(e Event) {
	if e.Forwarded {
		r.forwarded.Add(1)
	}
	if e.Fault != "" {
		r.injected.Add(1)
	}
	if e.UpstreamError {
		r.upstream.Add(1)
	}
	if e.Outcome == Cancelled {
		r.cancelled.Add(1)
	}
	if r.recent != nil {
		r.recent.recordRequest(e)
	}
	if r.logger == nil {
		return
	}
	attrs := []slog.Attr{
		slog.Uint64("request_id", e.ID),
		slog.Uint64("revision", e.Revision),
		slog.Time("timestamp", e.Started.UTC()),
		slog.String("method", e.Method),
		slog.String("path", e.Path),
		slog.Int("status", e.Status),
		slog.Int64("duration_us", e.Duration.Microseconds()),
		slog.String("outcome", string(e.Outcome)),
		slog.Bool("forwarded", e.Forwarded),
		slog.Bool("upstream_error", e.UpstreamError),
	}
	if e.Service != "" {
		attrs = append(attrs, slog.String("service", e.Service))
	}
	if e.Scenario != "" {
		attrs = append(attrs, slog.String("scenario", e.Scenario))
	}
	if e.Forwarded {
		attrs = append(attrs, slog.Int64("upstream_duration_us", e.UpstreamDuration.Microseconds()))
	}
	if e.Fault != "" {
		attrs = append(attrs, slog.String("fault", string(e.Fault)))
	}
	r.logger.LogAttrs(nil, slog.LevelInfo, "request", attrs...)
}

// Counts contains monotonic counters. During active traffic the values can advance independently.
func (r *Recorder) Counts() Counts {
	return Counts{r.total.Load(), r.forwarded.Load(), r.injected.Load(), r.upstream.Load(), r.cancelled.Load()}
}

func SafeMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions, http.MethodConnect, http.MethodTrace:
		return method
	default:
		return "OTHER"
	}
}

func SafePath(route string) string {
	if route == "" {
		return "[unrouted]"
	}
	if route == "/" {
		return "/[redacted]"
	}
	return route + "/[redacted]"
}
