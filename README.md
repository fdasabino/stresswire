# Stresswire

Stresswire is a local HTTP reverse proxy and test runner. It injects a dependency failure and checks how your application responds during and after the fault. The embedded console shows what happened on each request.

For example, a bank normally returns a balance of 42. During a simulated HTTP 503 the app serves a cached 40 with HTTP 200. A verified test checks the fallback, confirms that the intended bank call received the fault and checks for a live 42 after recovery.

## Install

[Install the v0.4.0 Developer Preview](docs/install.md) for macOS (Apple silicon or Intel), Linux (arm64 or amd64) or Windows x64. The native executable includes the console. No Go or Node.js installation is needed to run it.

| Goal | Start here |
| --- | --- |
| Run a local experiment on v0.4.0 | [Verified bank outage](docs/first-resilience-test.md) using the packaged runner and a synthetic Go fixture |
| Test my application | [Route one dependency](docs/integration-recipes.md) with [Go](examples/ecommerce/README.md), [Node.js / TypeScript](examples/ai-fallback/README.md) or [Python](examples/fintech/README.md) |
| Use the console | [Connect, author a test and inspect a run](docs/browser-integration.md) |
| Require a passing test in CI | [Packaged GitHub Actions example](docs/ci-resilience.md) and [JSON / JUnit evidence](docs/reports.md) |

## Try a bank outage locally

In the directory containing the verified executable, run this command. In PowerShell use `.\stresswire.exe demo`.

```sh
./stresswire demo
```

The embedded application, proxy and bank run on temporary loopback ports. Expect a verified pass and exit 0. Try `./stresswire demo --case missing-context` for an intentional inconclusive result (exit 3). Use `./stresswire demo --console` in a private terminal to inspect a fresh run. [Demo exports and shutdown](docs/cli.md#local-demo)

## Reference

- [CLI and exit codes](docs/cli.md) · [Compatibility policy](docs/compatibility.md) · [Configuration](docs/configuration.md) · [Management API](docs/management-api.md) · [OpenAPI](docs/openapi.json)
- [Scenarios and verified assertions](docs/resilience-testing.md) · [Banking recipes and negative controls](examples/resilience/recipes/README.md) · [Managed mode](examples/managed/README.md)
- [Platform support](docs/platform-compatibility.md) · [Releases](https://github.com/fdasabino/stresswire/releases) · [Build and distribution](docs/distribution.md)

## Security and maturity

Use this developer preview in trusted development and test environments. The proxy data listener has no client authentication. The separate management listener requires numeric loopback, an operator or browser credential, and exact Host validation. Browser writes also require same-origin checks. Keep configuration, SQLite state and credentials private, and use trusted upstreams and DNS. Stresswire verifies HTTPS upstream certificates. [Security policy and threat model](SECURITY.md)

A verified pass establishes the configured assertions. [Restored communication](docs/resilience-testing.md#what-recovered-proves) can include HTTP 404. Check the application result explicitly to test business recovery. Results depend on correct test-context propagation. Evidence and persisted history are bounded, and tests can trigger real application side effects. Keep test data isolated. [Execution model and limits](docs/resilience-testing.md), [architecture](ARCHITECTURE.md), [release readiness](docs/release-readiness.md)

Stresswire is licensed under [Apache 2.0](LICENSE). See [third-party notices](NOTICE), [contribution guidance](CONTRIBUTING.md) and the [changelog](CHANGELOG.md).
