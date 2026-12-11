# Stresswire v0.1.0 developer preview · draft

Stresswire is a local HTTP reverse proxy for testing how your application handles dependency failures. It routes requests to configured HTTP and HTTPS upstreams and can inject latency, HTTP errors, rate limits, replacement responses and malformed JSON. Request outcomes distinguish an injected fault from a genuine upstream failure.

- Start from versioned YAML or use managed mode to edit routes and scenarios through the embedded console and authenticated local API. Managed configuration and run history persist in SQLite.
- Run isolated resilience suites from the CLI or console. Check application responses and evidence from dependency calls that propagate the test context. Use the CLI exit status to gate CI and retain JSON and JUnit reports.
- Verified synthetic examples cover banking fallback and recovery, checkout retries, malformed data in a fintech application, and provider fallback after rate limiting. The propagation recipes cover Go, Node.js/TypeScript and Python. [Integration recipes](integration-recipes.md), [CI guide](ci-resilience.md)

## Install and try the banking suite

From a reviewed checkout, install with `go install -trimpath ./cmd/stresswire` using Go 1.27.5. Local candidate archives include a standalone executable, embedded console, SHA-256 checksums, SPDX inventory and dependency notices. Verify the archive checksum before extracting. A Linux arm64 Docker candidate was also verified locally. [Distribution](distribution.md)

1. From the checkout, run `go run ./examples/resilience` and leave the banking fixture running.
2. In another terminal, run the command below. The passing case exits `0` and writes both reports. Run `deliberately-wrong-contract` with new report paths to see an assertion failure exit `1`.

```sh
stresswire test --config examples/resilience/bootstrap.yaml \
  --targets examples/resilience/targets.yaml --suite-file examples/resilience/suite.yaml \
  --case fallback-and-recovery --json banking-run.json --junit banking-run.xml
```

## Environments and limitations

The preview baseline has native macOS arm64 and hosted Linux amd64 verification. The Intel Mac candidate ran the banking suite under Rosetta. The Linux arm64 candidate passed Docker runtime checks in an arm64 Linux VM. A Windows amd64 archive builds, with native Windows verification pending. See the matrix for hosted, browser and OS-specific coverage. [Platform compatibility](platform-compatibility.md)

Use the preview in trusted development and test environments. The proxy data listener has no client authentication. The management listener requires numeric loopback and credentials, with exact Host and browser-origin checks. Keep configuration, state and tokens private. TLS verification stays enabled for configured HTTPS upstreams. [Threat model](../SECURITY.md)

A passing run establishes the behaviour covered by the configured assertions and available evidence. Required dependency evidence depends on correct test-context propagation. Capture and report retention are bounded, and timed browser-session expiry during a run, native Safari and assistive-technology coverage remain open. The proposed version and public distribution are pending operator approval. [Checkpoint G1 report](checkpoint-g1-report.md)
