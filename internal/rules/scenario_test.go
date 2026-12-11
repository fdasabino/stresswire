package rules

import (
	"testing"

	"github.com/stresswire/stresswire/internal/faults"
)

func TestMatchAndPrecedence(t *testing.T) {
	s := NewScenario("scenario", nil, []Rule{
		{Match{"GET", "/accounts"}, faults.Fault{Type: faults.HTTPError, Probability: 0}},
		{Match{"GET", ""}, faults.Fault{Type: faults.RateLimit, Probability: 1}},
		{Match{"", "/accounts/"}, faults.Fault{Type: faults.Latency, Probability: 1}},
	})
	for _, tc := range []struct {
		method string
		path   string
		fault  faults.Type
		inject bool
	}{
		{"GET", "/accounts", faults.HTTPError, false},
		{"GET", "/Accounts", faults.RateLimit, true},
		{"GET", "/", faults.RateLimit, true},
		{"POST", "/accounts", "", false},
		{"POST", "/accounts/", faults.Latency, true},
		{"get", "/accounts", "", false},
	} {
		fault, inject := s.Select(tc.method, tc.path)
		if fault.Type != tc.fault || inject != tc.inject {
			t.Errorf("%s %s: got %s %v, want %s %v", tc.method, tc.path, fault.Type, inject, tc.fault, tc.inject)
		}
	}
}

func TestSeededSequence(t *testing.T) {
	seed := int64(42)
	partial := Rule{Match{Path: "/sample"}, faults.Fault{Probability: .5}}
	withBoundaries := NewScenario("boundaries", &seed, []Rule{
		{Match{Path: "/always"}, faults.Fault{Probability: 1}},
		{Match{Path: "/never"}, faults.Fault{Probability: 0}},
		partial,
	})
	baseline := NewScenario("baseline", &seed, []Rule{partial})
	var hits int
	for i := 0; i < 100; i++ {
		withBoundaries.Select("GET", "/always")
		withBoundaries.Select("GET", "/never")
		withBoundaries.Select("GET", "/absent")
		_, first := withBoundaries.Select("GET", "/sample")
		_, second := baseline.Select("GET", "/sample")
		if first != second {
			t.Fatalf("different decision at index %d", i)
		}
		if first {
			hits++
		}
	}
	if hits != 48 {
		t.Fatalf("seed 42 produced %d hits, want 48", hits)
	}
}
