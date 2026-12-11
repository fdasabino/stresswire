# Stresswire v0.1.0 · First developer preview

Stresswire is a local HTTP reverse proxy and test runner for checking how applications handle dependency failures. Point a dependency at the proxy, inject a fault, and check how the application retries, falls back or recovers.

- Inject latency, HTTP errors, rate limits, replacement responses and malformed JSON for configured HTTP and HTTPS dependencies.
- Run repeatable resilience scenarios from YAML. The runner isolates scenario activation and uses a short-lived test context to attribute proxy evidence to the current step.
- Use managed mode for a local SQLite catalog and embedded browser console, or run standalone tests in CI. Exit status drives the CI gate. JSON contains execution evidence, and JUnit integrates with test tooling.

## Install and verify

Download the archive for your platform and `SHA256SUMS` from this release. Compare the archive's SHA-256 with its row in the manifest, then extract it and run `stresswire version --json` from the extracted directory. For example, on macOS arm64 use the following commands.

```sh
grep '  stresswire-v0.1.0-darwin-arm64.tar.gz$' SHA256SUMS | shasum -a 256 -c -
tar -xzf stresswire-v0.1.0-darwin-arm64.tar.gz
./darwin-arm64/stresswire version --json
```

On Linux use `sha256sum`; on Windows use `Get-FileHash -Algorithm SHA256`. Archives include the executable, licence and third-party notices, `BUILDINFO.json` and an SPDX inventory. To install from source, check out `v0.1.0` and run `go install -mod=readonly -trimpath ./cmd/stresswire` with Go 1.27.5. [Archive verification](https://github.com/fdasabino/stresswire/blob/v0.1.0/docs/distribution.md)

## Try the banking example

From a source checkout of `v0.1.0`, run `go run ./examples/resilience` and leave it running. In another terminal at the checkout root, run the following command using the installed or extracted executable on your `PATH`.

```sh
stresswire test --config examples/resilience/bootstrap.yaml \
  --targets examples/resilience/targets.yaml --suite-file examples/resilience/suite.yaml \
  --case fallback-and-recovery --json banking-run.json --junit banking-run.xml
```

The case injects HTTP 503 at the banking dependency and checks for an application fallback and recovery. Expect exit `0`. Run `deliberately-wrong-contract` with fresh report paths to see an assertion failure exit `1`. [First-test tutorial](https://github.com/fdasabino/stresswire/blob/v0.1.0/docs/first-resilience-test.md), [CI example](https://github.com/fdasabino/stresswire/blob/v0.1.0/docs/ci-resilience.md)

## Platforms and limits

Native hosted Go and CLI checks passed on macOS arm64 and Intel, Linux amd64 and arm64, and Windows amd64 during G1. On Windows, use an operator-provisioned private local NTFS directory. ACL enforcement, console-control delivery and automatic browser launch are outside the verified Windows scope. See the platform matrix for container and browser evidence. [Platform verification](https://github.com/fdasabino/stresswire/blob/v0.1.0/docs/platform-compatibility.md)

Use this developer preview in trusted development and test environments. The proxy data listener has no client authentication. The separate management listener requires numeric loopback, credentials and exact Host validation, with additional same-origin checks for browser requests. Keep configuration, state and tokens private. TLS verification remains enabled for configured HTTPS upstreams. [Threat model](https://github.com/fdasabino/stresswire/blob/v0.1.0/SECURITY.md)

A passing run establishes the behaviour covered by the configured assertions and available evidence. Results depend on correct test-context propagation. Capture and report retention are bounded, and tests can have real application side effects. Stresswire is licensed under Apache 2.0.
