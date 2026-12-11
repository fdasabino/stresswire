package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/stresswire/stresswire/internal/telemetry"
)

type requestStateKey struct{}

type requestState struct {
	event          telemetry.Event
	ctx            context.Context
	transportError error
	upstreamStatus int
	upstreamRead   error
}

func (s *requestState) finish(w *statusWriter, incoming context.Context) {
	s.event.Status = w.status
	s.event.Duration = time.Since(s.event.Started)
	switch {
	case s.ctx != nil && errors.Is(s.ctx.Err(), context.DeadlineExceeded):
		s.event.Outcome = telemetry.Deadline
		// A deadline before dispatch, for instance during injected latency,
		// cannot indicate an upstream failure.
		s.event.UpstreamError = s.event.Forwarded && w.err == nil
	case incoming.Err() != nil:
		s.event.Outcome = telemetry.Cancelled
		s.event.UpstreamError = s.upstreamStatus >= 500
	case s.transportError != nil || s.upstreamRead != nil || s.upstreamStatus >= 500:
		s.event.Outcome = telemetry.UpstreamFailure
		s.event.UpstreamError = true
	case w.err != nil:
		s.event.Outcome = telemetry.Interrupted
	case s.event.Forwarded:
		s.event.Outcome = telemetry.Forwarded
	}
}

type observedTransport struct {
	transport *http.Transport
}

func (t observedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	state := r.Context().Value(requestStateKey{}).(*requestState)
	state.event.Forwarded = true
	start := time.Now()
	response, err := t.transport.RoundTrip(r)
	state.event.UpstreamDuration = time.Since(start)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusSwitchingProtocols {
		_ = response.Body.Close()
		return nil, errors.New("upstream protocol switch refused")
	}
	state.upstreamStatus = response.StatusCode
	response.Body = observedBody{response.Body, state}
	return response, nil
}

type observedBody struct {
	io.ReadCloser
	state *requestState
}

func (b observedBody) Read(buf []byte) (int, error) {
	n, err := b.ReadCloser.Read(buf)
	if err != nil && err != io.EOF {
		b.state.upstreamRead = err
	}
	return n, err
}

type statusWriter struct {
	http.ResponseWriter
	status int
	err    error
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusWriter) WriteHeader(status int) {
	if status >= 200 && w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	w.err = err
	return n, err
}
