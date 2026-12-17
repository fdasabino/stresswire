# Stresswire

Stresswire is a local HTTP reverse proxy and test runner for checking how an application handles dependency failures. Route an HTTP or HTTPS dependency through Stresswire, inject a fault, and assert what the application returns and what happens after recovery. Use it to test fallbacks, retry limits, timeouts, rate limiting and responses an application cannot parse.

Load testing measures how a system behaves as traffic or concurrency increases. Stresswire exercises specific failure cases at ordinary request volumes. Its resilience runner calls the application under test, and the application forwards a short-lived test context on calls to the proxied dependency. This lets Stresswire apply faults only to the test and attribute dependency observations to the right step.

## Install

The [v0.3.0 Developer Preview](https://github.com/fdasabino/stresswire/releases/tag/v0.3.0) targets macOS arm64 and Intel, Linux amd64 and arm64, and Windows amd64. Download the archive for your system, verify its SHA-256 checksum, and extract the executable. The console is embedded and runs without Node.js. [Releases](https://github.com/fdasabino/stresswire/releases), [platform verification](docs/platform-compatibility.md), [archive verification](docs/distribution.md)

To install from a source checkout, use Go 1.27.5. From the repository root in a POSIX shell, install the executable into `bin/`.

```sh
GOBIN="$PWD/bin" go install -mod=readonly -trimpath ./cmd/stresswire
./bin/stresswire version --json
```

On Windows PowerShell, set `$env:GOBIN = Join-Path (Get-Location) 'bin'`, run the same `go install` command and invoke `./bin/stresswire.exe`. For a downloaded archive, use the path to the extracted executable in the examples below.

## Try a bank outage locally

Use a build of this branch for the new demo. The published v0.3.0 preview predates this command. From the directory containing the executable, run `./stresswire demo` on macOS or Linux, or `.\stresswire.exe demo` in PowerShell. No application, credentials, project files or network service are required.

The bank normally returns 42. Stresswire injects HTTP 503 into one bank request. The application returns its cached balance of 40 with HTTP 200. The test checks the fallback and verifies that the bank responds again with a live balance after the fault is removed.

Run `./stresswire demo --case missing-context` to see why HTTP 200 alone cannot prove recovery. Exit 3 is intentional. To inspect a fresh result, use `./stresswire demo --console` in a private terminal and open the printed URL manually. See [exports and console access](docs/cli.md#local-demo).

## Quickstart with a source checkout

For standalone verified HTTP 503, latency and HTTP 429 experiments and their negative controls, see the [banking recipes](examples/resilience/recipes/README.md) and [v0.2.0 Developer Preview notes](docs/release-notes-v0.2.0.md).

From the source checkout, start the synthetic application and its banking dependency. The example uses loopback ports 8080, 8091 and 8092.

```sh
go run ./examples/resilience
```

Wait for the `application=… dependency=…` line. In a second terminal at the repository root, run the passing case with two fresh report paths.

```sh
./bin/stresswire test --config examples/resilience/bootstrap.yaml \
  --targets examples/resilience/targets.yaml --suite-file examples/resilience/suite.yaml \
  --case fallback-and-recovery --json banking-run.json --junit banking-run.xml
```

The `banking-outage` scenario returns an injected HTTP 503 for dependency requests to `/balance`. The suite checks that the application sets `X-Test-Mode: fallback` during the outage, that the dependency call saw the injected fault, and that the application returns to its live balance after the fault is removed. The command exits `0` and releases its standalone proxy. The tutorial also covers `init`, offline validation, an assertion that exits `1`, and the embedded console. [First-test tutorial](docs/first-resilience-test.md), [suite YAML](examples/resilience/suite.yaml)

## Operation and CI

- **File mode.** Use `stresswire start --config FILE` for a proxy with services and scenarios defined in YAML. Supported faults include latency, HTTP errors, rate limits, replacement responses and malformed JSON. [Configuration](docs/configuration.md)
- **Standalone tests.** Use `stresswire test` with a config, target allowlist and suite file. Each run owns a temporary proxy and an isolated scenario activation. Gate CI on the exit status and keep JSON for detailed evidence and JUnit for test tooling. [CI guide](docs/ci-resilience.md), [report formats](docs/reports.md)
- **Managed mode.** Use `stresswire start --db FILE` with a private state directory for a local SQLite catalog, revisioned configuration and bounded run history. The embedded console serves on the separate loopback management listener. Use `stresswire ui` to mint a one-time browser code and open the console. [Managed example](examples/managed/README.md), [browser authentication](docs/browser-integration.md), [CLI reference](docs/cli.md)

## Security and maturity

Use this developer preview in trusted development and test environments. The proxy data listener has no client authentication. The separate management listener requires numeric loopback, an operator or browser credential, and exact Host validation. Browser writes also require same-origin checks. Keep configuration, SQLite state and credentials private, and use trusted upstreams and DNS. Stresswire verifies HTTPS upstream certificates. [Security policy and threat model](SECURITY.md)

A passing suite establishes the behaviour covered by its configured assertions and available evidence. Results depend on correct test-context propagation. Evidence and persisted history are bounded, and tests can trigger real application side effects. Keep test data isolated. [Execution model and limits](docs/resilience-testing.md), [architecture](ARCHITECTURE.md), [release readiness](docs/release-readiness.md)

Stresswire is licensed under [Apache 2.0](LICENSE). See [third-party notices](NOTICE), [contribution guidance](CONTRIBUTING.md) and the [changelog](CHANGELOG.md).
