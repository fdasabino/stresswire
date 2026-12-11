package rules

import (
	"math/rand"
	"sync"

	"github.com/stresswire/stresswire/internal/faults"
)

type Match struct {
	Method string `yaml:"method"`
	Path   string `yaml:"path"`
}

type Rule struct {
	Match Match
	Fault faults.Fault
}

type Scenario struct {
	Name  string
	rules []Rule
	mu    sync.Mutex
	rng   *rand.Rand
}

func NewScenario(name string, seed *int64, rules []Rule) *Scenario {
	s := &Scenario{Name: name, rules: append([]Rule(nil), rules...)}
	if seed != nil {
		s.rng = rand.New(rand.NewSource(*seed))
	}
	return s
}

// Select returns the decision for the first matching rule, including misses.
func (s *Scenario) Select(method, path string) (faults.Fault, bool) {
	for _, rule := range s.rules {
		if (rule.Match.Method == "" || rule.Match.Method == method) &&
			(rule.Match.Path == "" || rule.Match.Path == path) {
			return rule.Fault, s.inject(rule.Fault.Probability)
		}
	}
	return faults.Fault{}, false
}

func (s *Scenario) inject(probability float64) bool {
	switch probability {
	case 0:
		return false
	case 1:
		return true
	}
	if s.rng == nil {
		return rand.Float64() < probability
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rng.Float64() < probability
}
