package management

import (
	"context"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/telemetry"
)

const (
	streamPath         = prefix + "/events/stream"
	maxEventStreams    = 4
	pollInterval       = 100 * time.Millisecond
	heartbeatInterval  = 10 * time.Second
	streamWriteTimeout = 2 * time.Second
)

type cursor struct {
	process  string
	sequence uint64
}

func parseCursor(value string) (cursor, bool) {
	process, seq, ok := strings.Cut(value, ":")
	if !ok || len(process) != 32 || process != strings.ToLower(process) || seq == "" || len(seq) > 20 {
		return cursor{}, false
	}
	if _, err := hex.DecodeString(process); err != nil {
		return cursor{}, false
	}
	n, err := strconv.ParseUint(seq, 10, 64)
	return cursor{process, n}, err == nil && strconv.FormatUint(n, 10) == seq
}

func requestedCursor(r *http.Request) (cursor, bool) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	values := q["cursor"]
	headers := r.Header.Values("Last-Event-ID")
	if err != nil || len(q) > 1 || (len(q) == 1 && len(values) != 1) || len(headers) > 1 {
		return cursor{}, false
	}
	var fromQuery cursor
	if len(values) == 1 {
		var ok bool
		fromQuery, ok = parseCursor(values[0])
		if !ok {
			return cursor{}, false
		}
	}
	if len(headers) == 1 {
		return parseCursor(headers[0])
	}
	return fromQuery, true
}

type streamReady struct {
	Process string `json:"process_id"`
	telemetry.Window
}

type streamReset struct {
	Process string `json:"process_id"`
	Reason  string `json:"reason"`
}

type streamGap struct {
	FirstMissing uint64 `json:"first_missing"`
	LastMissing  uint64 `json:"last_missing"`
	Earliest     uint64 `json:"earliest"`
}

type eventWriter struct {
	output     http.ResponseWriter
	controller *http.ResponseController
	process    string
	ctx        context.Context
	revoked    <-chan struct{}
	shutdown   <-chan struct{}
}

func (s eventWriter) stopped() bool {
	select {
	case <-s.ctx.Done():
		return true
	case <-s.revoked:
		return true
	case <-s.shutdown:
		return true
	default:
		return false
	}
}

func (s eventWriter) write(frame string) bool {
	if s.stopped() {
		return false
	}
	deadline := time.Now().Add(streamWriteTimeout)
	if expiry, ok := s.ctx.Deadline(); ok && expiry.Before(deadline) {
		deadline = expiry
	}
	if err := s.controller.SetWriteDeadline(deadline); err != nil {
		return false
	}
	if _, err := io.WriteString(s.output, frame); err != nil {
		return false
	}
	if err := s.controller.Flush(); err != nil {
		return false
	}
	// The next frame sets a new deadline. Idle periods can exceed the
	// per-write budget without expiring the socket.
	return s.controller.SetWriteDeadline(time.Time{}) == nil
}

func (s eventWriter) send(kind string, sequence uint64, body any) bool {
	message, err := json.Marshal(body, config.JSONOptions())
	if err != nil {
		return false
	}
	return s.write("id: " + s.process + ":" + strconv.FormatUint(sequence, 10) + "\nevent: " + kind + "\ndata: " + string(message) + "\n\n")
}

// StopStreams releases idle readers before the management listener drains.
func (a *API) StopStreams() {
	a.stopStreams.Do(func() { close(a.streamStop) })
}

func (a *API) streamEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		fail(w, http.StatusMethodNotAllowed, "method_not_allowed", "event streaming requires GET")
		return
	}
	resume, valid := requestedCursor(r)
	if !valid {
		fail(w, http.StatusBadRequest, "invalid_event_cursor", "expected a valid process and sequence cursor")
		return
	}
	select {
	case <-a.streamStop:
		fail(w, http.StatusServiceUnavailable, "stream_unavailable", "event streaming is stopping")
		return
	default:
	}
	select {
	case a.streams <- struct{}{}:
		defer func() { <-a.streams }()
	default:
		fail(w, http.StatusServiceUnavailable, "stream_capacity", "live event stream limit reached")
		return
	}
	ctx := r.Context()
	auth := ctx.Value(authContextKey{}).(authorisation)
	var revoked <-chan struct{}
	if auth.session != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, auth.session.expires)
		defer cancel()
		revoked = auth.session.done
	}
	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Time{}); err != nil {
		fail(w, http.StatusServiceUnavailable, "stream_unavailable", "event streaming requires write deadline support")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	writer := eventWriter{w, controller, a.processID, ctx, revoked, a.streamStop}
	window := a.recent.Window()
	after := window.Latest
	resetReason := ""
	switch {
	case resume.process == "":
	case resume.process != a.processID:
		resetReason = "process_changed"
	case resume.sequence > window.Latest:
		resetReason = "cursor_ahead"
	default:
		after = resume.sequence
	}
	if resetReason != "" && !writer.send("reset", after, streamReset{a.processID, resetReason}) {
		return
	}
	if !writer.send("ready", after, streamReady{a.processID, window}) {
		return
	}
	if !a.replay(writer, &after) {
		return
	}
	poll := time.NewTicker(pollInterval)
	defer poll.Stop()
	heartbeat := time.NewTicker(a.heartbeat)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-revoked:
			return
		case <-a.streamStop:
			return
		case <-poll.C:
			if !a.replay(writer, &after) {
				return
			}
		case <-heartbeat.C:
			if !writer.write(": heartbeat\n\n") {
				return
			}
		}
	}
}

func (a *API) replay(writer eventWriter, after *uint64) bool {
	page := a.recent.Read(*after, telemetry.MaxEventPage)
	if page.Earliest > 0 && *after < page.Earliest-1 {
		earliest := page.Earliest
		if !writer.send("gap", earliest-1, streamGap{*after + 1, earliest - 1, earliest}) {
			return false
		}
		*after = earliest - 1
	}
	for _, event := range page.Items {
		if !writer.send(event.Kind, event.Sequence, event) {
			return false
		}
		*after = event.Sequence
	}
	return true
}
