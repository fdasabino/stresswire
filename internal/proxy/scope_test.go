package proxy

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

func TestPrivateScopeRejectsInvalidAndBoundsEvidence(t *testing.T) {
	cfg, err := config.Parse(strings.NewReader(`
services:
- {name: bank, route: /bank, upstream: 'http://127.0.0.1:18083'}
scenarios:
- name: test-outage
  enabled: true
  service: bank
  rules: [{fault: {type: http_error, status: 503}}]
`))
	if err != nil {
		t.Fatal(err)
	}
	h := New(cfg, telemetry.New(nil))
	h.Publish(h.Prepare(config.Config{}, 8))
	scope, err := h.Observe(t.Context(), h.Prepare(cfg, 7))
	if err != nil {
		t.Fatal(err)
	}
	serve := func(values ...string) int {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/bank/account", nil)
		for _, value := range values {
			req.Header.Add(ContextHeader, value)
		}
		h.ServeHTTP(recorder, req)
		return recorder.Code
	}
	if serve() != 404 || serve("wrong") != 403 || serve(scope.Token(), scope.Token()) != 403 {
		t.Fatal("invalid context selected private snapshot")
	}
	for i := 0; i <= MaxObservationEvents; i++ {
		if code := serve(scope.Token()); code != 503 {
			t.Fatalf("scope lost fault activation: %d", code)
		}
	}
	events, gap := scope.Close()
	if len(events) != MaxObservationEvents || gap.Overflow != 1 || gap.Pending != 0 || events[0].Request.Revision != 7 || events[0].FaultAt.IsZero() {
		t.Fatalf("unexpected evidence capture: %d gap=%+v", len(events), gap)
	}
	if serve(scope.Token()) != 403 || serve() != 404 {
		t.Fatal("scope close affected live config or left a usable capability")
	}
}

func TestClosingObservationCancelsOutstandingRequestContext(t *testing.T) {
	h := New(config.Config{}, telemetry.New(nil))
	scope, err := h.Observe(t.Context(), h.Prepare(config.Config{}, 8))
	if err != nil {
		t.Fatal(err)
	}
	if !scope.begin([]string{scope.Token()}) {
		t.Fatal("scope not admitted")
	}
	if _, gap := scope.Close(); gap.Pending != 1 || gap.Overflow != 0 || scope.ctx.Err() != context.Canceled {
		t.Fatal("scope did not report and cancel outstanding work")
	}
	scope.complete(Observation{})
	if scope.begin([]string{scope.Token()}) {
		t.Fatal("closed scope readmitted token")
	}
}
