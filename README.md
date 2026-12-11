# Stresswire

**Break things before they break you.**

Stresswire is a local HTTP reverse proxy for testing how your application handles dependency failures. It routes traffic to explicitly configured HTTP or HTTPS services and applies synthetic HTTP errors, latency, HTTP 429 responses, replacement responses, or malformed JSON. Request outcomes distinguish injected faults from genuine upstream errors.

Use file mode for versioned YAML fixtures and CI, or managed mode to update routes, scenarios and activation state through an authenticated loopback API without restarting. Managed mode stores the configuration in local SQLite and keeps only bounded, redacted recent events in memory. Both modes run in one executable.

## Quickstart

Requires Go 1.27.5. A first source build downloads the pinned Go modules. The compiled executable includes the console and runs the example entirely on loopback.

```sh
make build
```

In one terminal, start the synthetic account application and banking dependency.

```sh
go run ./examples/resilience
```

In another terminal, run the passing resilience case and write both reports.

```sh
./bin/stresswire test --config examples/resilience/bootstrap.yaml \
  --targets examples/resilience/targets.yaml --suite-file examples/resilience/suite.yaml \
  --case fallback-and-recovery --json banking-run.json --junit banking-run.xml
```

The test checks the application's baseline, fallback during an injected banking outage, and recovery. The standalone command starts and stops an isolated loopback proxy. The [first test tutorial](docs/first-resilience-test.md) also shows a deliberately failing expectation.

## Workflows

- Use `stresswire start --config FILE` for the file-based proxy. Use `--db FILE` to enable the managed mode and embedded console. The [file example](examples/basic/README.md) and [managed example](examples/managed/README.md) cover both.
- Use `stresswire ui` with the management address and private token file to issue a one-time console code. [CLI reference](docs/cli.md)
- Run [checkout](examples/ecommerce/README.md), [account balance](examples/fintech/README.md), and [provider fallback](examples/ai-fallback/README.md) examples. [Capability propagation recipes](docs/integration-recipes.md)
- Gate automation on the test exit code and retain JSON and JUnit evidence. [CI guide](docs/ci-resilience.md), [report formats](docs/reports.md)
- Run `make verify` for Go checks, `make web-verify` for the embedded client, and `make smoke-cli` for the CLI and synthetic projects. [Verification guide](docs/verification.md)

- [Configuration](docs/configuration.md) and [ownership](docs/configuration-lifecycle.md)
- [Management API](docs/management-api.md) and [OpenAPI contract](docs/openapi.json)
- [Architecture](ARCHITECTURE.md), [persistence](docs/persistence.md), and [event model](docs/event-model.md)
- [Threat model](SECURITY.md) and [roadmap](ROADMAP.md)

## Platform and release status

Local candidate archives include the executable, embedded console, SHA-256 checksums, SPDX inventory and dependency notices. macOS arm64 is the locally exercised runtime. Linux, Windows and Intel macOS candidates have separate verification requirements. [Platform compatibility](docs/platform-compatibility.md), [local distribution](docs/distribution.md), [release gates](docs/release-readiness.md)

## Known limitations

Keep both listeners in an authorised development or testing environment. Application targets and upstream routes are operator-configured and use trusted DNS. Test evidence is bounded in memory and retained run reports are limited on disk. A passing run establishes evidence for the requests, fault scope and recovery assertions that it exercised. Production conditions extend beyond that evidence.

The project is licensed under [Apache 2.0](LICENSE).
