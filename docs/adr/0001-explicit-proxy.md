# ADR 0001 · Explicit proxy with startup snapshots

Status: Accepted for Checkpoint A

Use a single Go executable and a startup YAML snapshot. A longest, segment-boundary route prefix selects a configured origin. Strip that prefix and append the remaining path to the origin’s configured base path. The path used for fault matching is relative to the service, before the upstream base path is added.

Permit one enabled scenario per service. Use the first matching rule and evaluate its probability once. A probability miss forwards immediately. Scope the random stream to the scenario to keep controlled sequential experiments reproducible across service activity.

Execute faults before contacting the upstream. A delay can be followed by a genuine response or transport failure. A synthetic response stands in for the entire upstream interaction. Telemetry captures the fault independently from the observed outcome.

Use Go’s standard transport with direct dialling and certificate verification. Configuration authorises the destination authority. Address reachability and DNS trust remain operator responsibilities so synthetic loopback upstreams work without special exceptions.

Use [Go 1.27.5](https://go.dev/doc/devel/release#go1.27.5) and [YAML v3](https://pkg.go.dev/go.yaml.in/yaml/v3@v3.0.6) as the proxy baseline. YAML v3 supplies strict structured decoding. Managed mode adds the SQLite driver described in [ADR 0003](0003-sqlite-driver.md). CI vulnerability checking uses [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck@v1.10.0).
