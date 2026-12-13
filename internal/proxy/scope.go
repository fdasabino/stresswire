package proxy

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/fdasabino/stresswire/internal/telemetry"
)

// ContextHeader selects a short-lived private snapshot. It is never forwarded upstream.
const ContextHeader = "X-Stresswire-Test-Context"
const MaxObservationEvents = 128

type Observation struct {
	Request           telemetry.Event
	FaultAt           time.Time
	UpstreamResponded bool
}

// ObservationGap describes what was unavailable when the scope closed.
type ObservationGap struct {
	Overflow int `json:"overflow,omitempty"`
	Pending  int `json:"pending,omitempty"`
}

func (g ObservationGap) Incomplete() bool { return g.Overflow != 0 || g.Pending != 0 }

// Scope owns the bounded observations and cancellation for one private request step.
type Scope struct {
	handler  *Handler
	snapshot *Snapshot
	ctx      context.Context
	cancel   context.CancelFunc
	token    string

	mu       sync.Mutex
	closed   bool
	active   int
	overflow int
	events   []Observation
}

func (h *Handler) Observe(ctx context.Context, snapshot *Snapshot) (*Scope, error) {
	var secret [32]byte
	rand.Read(secret[:])
	window, cancel := context.WithCancel(ctx)
	scope := &Scope{
		handler: h, snapshot: snapshot, ctx: window, cancel: cancel,
		token: hex.EncodeToString(secret[:]), events: make([]Observation, 0, MaxObservationEvents),
	}
	if !h.scope.CompareAndSwap(nil, scope) {
		cancel()
		return nil, errors.New("private proxy observation already in use")
	}
	return scope, nil
}

func (s *Scope) Token() string { return s.token }

// begin linearises admission against close. Pending upstream work uses the
// caller context and also stops when the scope is closed.
func (s *Scope) begin(values []string) bool {
	if len(values) != 1 || subtle.ConstantTimeCompare([]byte(values[0]), []byte(s.token)) != 1 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.ctx.Err() != nil {
		return false
	}
	s.active++
	return true
}

func (s *Scope) complete(event Observation) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active--
	if s.closed {
		return
	}
	if len(s.events) == MaxObservationEvents {
		s.overflow++
		return
	}
	s.events = append(s.events, event)
}

func (s *Scope) Close() (events []Observation, gap ObservationGap) {
	s.mu.Lock()
	s.closed = true
	events = slices.Clone(s.events)
	gap = ObservationGap{Overflow: s.overflow, Pending: s.active}
	s.mu.Unlock()
	s.cancel()
	s.handler.scope.CompareAndSwap(s, nil)
	return events, gap
}
