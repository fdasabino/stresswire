package telemetry

import (
	"sync"
	"testing"

	"github.com/stresswire/stresswire/internal/faults"
)

func TestRecentOverflowAndCounters(t *testing.T) {
	recent := &Recent{}
	recorder := NewWithEvents(nil, recent)
	for range EventCapacity + 8 {
		id := recorder.Start()
		recorder.Record(Event{ID: id, Forwarded: true, Fault: faults.Latency, UpstreamError: true})
	}
	recent.RecordChange(Change{Revision: 2, Action: "scenario_deactivated", Resource: "unavailable"})
	got := recent.Read(1, 2)
	if got.Earliest != 10 || got.Latest != EventCapacity+9 || got.Dropped != 9 || got.Next != 11 || len(got.Items) != 2 {
		t.Fatalf("old cursor page %+v", got)
	}
	first := got.Items[0]
	if first.Sequence != 10 || first.Request.ID != 10 || first.Request.Fault != faults.Latency || !first.Request.UpstreamError {
		t.Fatalf("entry %+v", first)
	}
	first.Request.Fault = ""
	if recent.Read(0, 1).Items[0].Request.Fault != faults.Latency {
		t.Fatal("reader changed the retained entry")
	}
	last := recent.Read(EventCapacity+8, 2).Items[0]
	if last.Change.Revision != 2 || last.Change.Resource != "unavailable" {
		t.Fatalf("change %+v", last)
	}
	want := Counts{EventCapacity + 8, EventCapacity + 8, EventCapacity + 8, EventCapacity + 8, 0}
	if recorder.Counts() != want {
		t.Fatalf("lost counters: %+v", recorder.Counts())
	}
}

func TestRecentReadersDoNotOwnDelivery(t *testing.T) {
	recent := &Recent{}
	recorder := NewWithEvents(nil, recent)
	recorder.Record(Event{ID: recorder.Start()})
	pinned := recent.Read(0, 1)
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for range EventCapacity {
				recorder.Record(Event{ID: recorder.Start()})
				recent.Read(0, 2)
			}
		})
	}
	workers.Wait()
	if pinned.Items[0].Request.ID != 1 || recent.Read(0, 1).Dropped != 1+3*EventCapacity {
		t.Fatal("retained page changed or writers could not advance independently")
	}
}
