package config

import (
	"strings"
	"testing"
	"time"
)

const minimal = `services:
  - name: synthetic
    route: /sample
    upstream: http://127.0.0.1:8081/base
`

func TestDefaultsAndActivation(t *testing.T) {
	cfg, err := Parse(strings.NewReader(minimal + `scenarios:
  - name: disabled
    service: synthetic
    rules:
      - fault: {type: malformed_json}
  - name: enabled
    enabled: true
    service: synthetic
    seed: -42
    rules:
      - match: {method: GET, path: /check}
        fault: {type: latency, duration: 25ms, probability: 1}
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := cfg.Services[0]
	if cfg.Server.Listen != "127.0.0.1:8080" || cfg.LogLevel != "info" || svc.Timeout != 10*time.Second {
		t.Fatalf("unexpected defaults: %+v %+v", cfg.Server, svc)
	}
	if svc.Scenario == nil || svc.Scenario.Name != "enabled" || svc.Upstream.Path != "/base" {
		t.Fatalf("unexpected service: %+v", svc)
	}
	fault, ok := svc.Scenario.Select("GET", "/check")
	if !ok || fault.Type != "latency" {
		t.Fatalf("unexpected fault: %+v, %v", fault, ok)
	}
}

func TestValidation(t *testing.T) {
	scenario := func(body string) string {
		return minimal + `scenarios:
  - name: test
    service: synthetic
    rules:
      - ` + body + "\n"
	}
	cases := []struct{ name, input, want string }{
		{"empty", "", "decode YAML"},
		{"list", "[]", "mapping"},
		{"unknown field", minimal + "srever: {}\n", "srever"},
		{"duplicate field", minimal + "logging: {}\nlogging: {}\n", "already defined"},
		{"extra document", minimal + "---\n{}", "exactly one"},
		{"anchor", "logging: &root {}\n" + minimal, "anchor"},
		{"null", "server: null\n" + minimal, "contains null"},
		{"large", strings.Repeat("x", MaxDocumentSize+1), "1 MiB"},
		{"non-numeric bind", "server: {listen: 'localhost:8080'}\n" + minimal, "server.listen"},
		{"zero port", "server: {listen: '127.0.0.1:0'}\n" + minimal, "server.listen"},
		{"zero limit", "server: {max_concurrent_requests: 0}\n" + minimal, "max_concurrent_requests"},
		{"zero timeout", minimal + "    timeout: 0s\n", ".timeout"},
		{"timeout order", "server: {read_timeout: 1s}\n" + minimal, "read_header_timeout"},
		{"unknown severity", minimal + "logging: {level: verbose}\n", "logging.level"},
		{"invalid route", strings.Replace(minimal, "/sample", "/sample/", 1), ".route"},
		{"invalid identifier", strings.Replace(minimal, "synthetic", "WithSpace", 1), ".name"},
		{"duplicate route", minimal + strings.Replace(strings.TrimPrefix(minimal, "services:\n"), "synthetic", "other", 1), "route duplicates"},
		{"credential", strings.Replace(minimal, "127.0.0.1", "user:secret@127.0.0.1", 1), ".upstream"},
		{"disabled still validated", scenario("fault: {type: invalid}"), ".fault"},
		{"unknown service", strings.Replace(scenario("fault: {type: malformed_json}"), "service: synthetic", "service: absent", 1), ".service"},
		{"invalid method", scenario("match: {method: get}\n        fault: {type: malformed_json}"), ".match.method"},
		{"invalid path", scenario("match: {path: /../a}\n        fault: {type: malformed_json}"), ".match.path"},
		{"invalid status", scenario("fault: {type: http_error, status: 200}"), "status"},
		{"irrelevant field", scenario("fault: {type: malformed_json, retry_after: 0}"), "fields that do not apply"},
		{"nan", scenario("fault: {type: malformed_json, probability: .nan}"), "probability"},
		{"infinite", scenario("fault: {type: malformed_json, probability: .inf}"), "probability"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tc.input))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
			if strings.Contains(err.Error(), "user:secret") {
				t.Fatal("upstream credentials leaked into validation error")
			}
		})
	}
}

func TestTwoEnabledScenarios(t *testing.T) {
	rules := `    enabled: true
    service: synthetic
    rules:
      - fault: {type: malformed_json}
`
	_, err := Parse(strings.NewReader(minimal + "scenarios:\n  - name: one\n" + rules + "  - name: two\n" + rules))
	if err == nil || !strings.Contains(err.Error(), "another enabled scenario") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(minimal)
	f.Add("scenarios: [{}]")
	f.Add("a: &a [*a]")
	f.Add("services: null\n---\n[]")
	f.Fuzz(func(t *testing.T, data string) {
		cfg, err := Parse(strings.NewReader(data))
		if err == nil && (len(cfg.Services) == 0 || cfg.Server.MaxConcurrentRequests < 1) {
			t.Fatalf("invalid successful configuration: %+v", cfg)
		}
	})
}
