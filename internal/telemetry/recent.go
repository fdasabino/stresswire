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

type Entry struct {
	Sequence uint64    `json:"sequence"`
	At       time.Time `json:"at"`
	Kind     string    `json:"kind"`
	Request  *Event    `json:"request,omitempty"`
	Change   *Change   `json:"change,omitempty"`
}

type Page struct {
	Items    []Entry `json:"items"`
	Earliest uint64  `json:"earliest"`
	Latest   uint64  `json:"latest"`
	Next     uint64  `json:"next"`
	Dropped  uint64  `json:"dropped"`
	Capacity int     `json:"capacity"`
}

// Keep payloads inline in the ring so a request completion does not allocate.
// The public Entry contains pointers only in copies produced for a reader.
type retainedEntry struct {
	sequence uint64
	at       time.Time
	kind     string
	request  Event
	change   Change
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

func (r *Recent) append(e retainedEntry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.latest++
	e.sequence = r.latest
	e.at = time.Now().UTC()
	r.slots[(e.sequence-1)%EventCapacity] = e
}

// Read copies at most one page. No caller or network I/O runs under the lock.
func (r *Recent) Read(after uint64, limit int) Page {
	limit = min(max(1, limit), MaxEventPage)
	page := Page{Items: make([]Entry, 0, limit), Next: after, Capacity: EventCapacity}
	r.mu.Lock()
	defer r.mu.Unlock()
	page.Latest = r.latest
	if page.Latest == 0 {
		return page
	}
	page.Earliest = page.Latest - min(page.Latest, EventCapacity) + 1
	page.Dropped = page.Earliest - 1
	if after >= page.Latest {
		return page
	}
	for seq := max(after+1, page.Earliest); seq <= page.Latest && len(page.Items) < limit; seq++ {
		retained := &r.slots[(seq-1)%EventCapacity]
		entry := Entry{Sequence: retained.sequence, At: retained.at, Kind: retained.kind}
		if retained.kind == "request_completed" {
			entry.Request = new(retained.request)
		} else {
			entry.Change = new(retained.change)
		}
		page.Items = append(page.Items, entry)
		page.Next = seq
	}
	return page
}
