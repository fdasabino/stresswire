# Stresswire

**Break things before they break you.**

Stresswire is a local HTTP reverse proxy for testing how your application handles dependency failures. It routes traffic to explicitly configured HTTP or HTTPS services and applies synthetic HTTP errors, latency, HTTP 429 responses, replacement responses, or malformed JSON. Request outcomes distinguish injected faults from genuine upstream errors.

Use file mode for versioned YAML fixtures and CI, or managed mode to update routes, scenarios and activation state through an authenticated loopback API without restarting. Managed mode stores the configuration in local SQLite and keeps only bounded, redacted recent events in memory. Both modes run in one executable.

## Build and run

Requires Go 1.27.5. Dependency downloads are needed for a first build. Running a built executable against local dependencies requires no external services.

```sh
make build
```

- **File mode.** In one terminal run `go run ./examples/basic`. In another run `make run`. The [file-mode example](examples/basic/README.md) shows forwarding, injected failures, and JSON logs.
- **Managed mode.** With the same synthetic upstream running, run `make run-managed`. The proxy listens on `127.0.0.1:8080`, the management API on `127.0.0.1:8082`, and the default example state lives under `.stresswire/`. Follow the [managed-mode example](examples/managed/README.md) to create and activate a scenario, inspect telemetry, and verify persisted settings after restart.

Open [the local console](http://127.0.0.1:8082/app/) in managed mode. Follow the [browser walkthrough](docs/browser-integration.md) to issue a one-time operator code. The console manages services and scenarios, shows live request details, and supports revision review and YAML transfer. Node is only needed to change or verify the frontend.

In managed mode, the [resilience runner](docs/resilience-testing.md) can execute portable test suites against allowlisted applications. It evaluates explicitly declared application and dependency assertions, then persists a bounded run report. Follow the [synthetic example](examples/resilience/README.md) to compare a successful fallback and recovery test with a deliberately failing expectation.

Use `make verify` for local checks, `make smoke-managed` for the managed example, and `make workload` for the asserted 10,000-request exercises. See the [verification guide](docs/verification.md) and [Checkpoint C2 report](docs/checkpoint-c2-report.md).

- [Configuration](docs/configuration.md) and [ownership](docs/configuration-lifecycle.md)
- [Management API](docs/management-api.md) and [OpenAPI contract](docs/openapi.json)
- [Architecture](ARCHITECTURE.md), [persistence](docs/persistence.md), and [event model](docs/event-model.md)
- [Threat model](SECURITY.md) and [roadmap](ROADMAP.md)

Stresswire is intended for authorised development and testing. The project is licensed under [Apache 2.0](LICENSE).
