package telemetry

import (
	"sync"
	"time"
)

const (
	EventCapacity = 1024
	MaxEventPage  = 100
)

type Change struct {
	Revision uint64 `json:"revision"`
	Action   string `json:"action"`
	Resource string `json:"resource,omitempty"`
}

type RunChange struct {
	ID    uint64 `json:"run_id"`
	Suite string `json:"suite"`
	State string `json:"state"`
}

type Entry struct {
	Sequence uint64     `json:"sequence"`
	At       time.Time  `json:"at"`
	Kind     string     `json:"kind"`
	Request  *Event     `json:"request,omitempty"`
	Change   *Change    `json:"change,omitempty"`
	Run      *RunChange `json:"run,omitempty"`
}

type Window struct {
	Earliest uint64 `json:"earliest"`
	Latest   uint64 `json:"latest"`
	Dropped  uint64 `json:"dropped"`
	Capacity int    `json:"capacity"`
}

type Page struct {
	Window
	Items []Entry `json:"items"`
	Next  uint64  `json:"next"`
}

// Keep payloads inline in the ring so a request completion does not allocate.
// The public Entry contains pointers only in copies produced for a reader.
type retainedEntry struct {
	sequence uint64
	at       time.Time
	kind     string
	request  Event
	change   Change
	run      RunChange
}

// Recent stores a fixed number of redacted observations in insertion order.
type Recent struct {
	mu     sync.Mutex
	slots  [EventCapacity]retainedEntry
	latest uint64
}

func (r *Recent) recordRequest(event Event) {
	r.append(retainedEntry{kind: "request_completed", request: event})
}

func (r *Recent) RecordChange(change Change) {
	r.append(retainedEntry{kind: "configuration_changed", change: change})
}

func (r *Recent) RecordRun(run RunChange) {
	r.append(retainedEntry{kind: "test_run_changed", run: run})
}

func (r *Recent) append(e retainedEntry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.latest++
	e.sequence = r.latest
	e.at = time.Now().UTC()
	r.slots[(e.sequence-1)%EventCapacity] = e
}

// Window returns retention metadata without copying an event page.
func (r *Recent) Window() Window {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.windowLocked()
}

// Request finds a completion by process-local request ID in the retained ring.
func (r *Recent) Request(id uint64) (Entry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for offset := uint64(0); offset < min(r.latest, EventCapacity); offset++ {
		slot := &r.slots[(r.latest-1-offset)%EventCapacity]
		if slot.kind == "request_completed" && slot.request.ID == id {
			return Entry{Sequence: slot.sequence, At: slot.at, Kind: slot.kind, Request: new(slot.request)}, true
		}
	}
	return Entry{}, false
}

func (r *Recent) windowLocked() Window {
	window := Window{Latest: r.latest, Capacity: EventCapacity}
	if r.latest > 0 {
		window.Earliest = r.latest - min(r.latest, EventCapacity) + 1
		window.Dropped = window.Earliest - 1
	}
	return window
}

// Read copies at most one page. No caller or network I/O runs under the lock.
func (r *Recent) Read(after uint64, limit int) Page {
	limit = min(max(1, limit), MaxEventPage)
	r.mu.Lock()
	defer r.mu.Unlock()
	page := Page{Window: r.windowLocked(), Next: after}
	if after >= page.Latest {
		return page
	}
	count := page.Latest - max(after, page.Dropped)
	page.Items = make([]Entry, 0, min(uint64(limit), count))
	for seq := max(after+1, page.Earliest); seq <= page.Latest && len(page.Items) < limit; seq++ {
		retained := &r.slots[(seq-1)%EventCapacity]
		entry := Entry{Sequence: retained.sequence, At: retained.at, Kind: retained.kind}
		switch retained.kind {
		case "request_completed":
			entry.Request = new(retained.request)
		case "configuration_changed":
			entry.Change = new(retained.change)
		case "test_run_changed":
			entry.Run = new(retained.run)
		}
		page.Items = append(page.Items, entry)
		page.Next = seq
	}
	return page
}
