# Stresswire product

**Break things before they break you.**

Stresswire is a local-first integration resilience engineering tool. An application points its dependency URLs at Stresswire, which forwards selected HTTP requests and injects configured failures at the dependency boundary.

## Problem and audience

Integration tests that exercise only successful dependency responses leave retry limits, timeout budgets, fallback paths, and recovery behaviour untested. Real provider incidents are a poor time to discover these gaps. Stresswire is for developers building HTTP integrations, test engineers maintaining synthetic environments, and platform teams adding repeatable resilience checks to CI.

## Workflows and MVP

1. Register a dependency by configuring an upstream URL and a local route. Update the application’s dependency base URL and verify normal forwarding.
2. Select a failure scenario and exercise the real client code. Use method and path matching to isolate a critical operation and observe how the client handles failure.
3. Save a scenario with the project. Run saved suites against synthetic dependencies with the CLI and retain JSON or JUnit reports in CI.

Checkpoint A delivers the executable, local YAML configuration, five pre-upstream fault types, and local telemetry. Checkpoint B adds authenticated local scenario management and persistent configuration. The MVP extends this with live traffic, assertion-driven execution, and a CI-friendly command. See [the roadmap](ROADMAP.md).

The intended environment is authorised development and testing. Production traffic management, transparent interception, application instrumentation, distributed coordination, hosted accounts, and arbitrary user scripts are outside the MVP.

## Related tools and potential differentiation

| Tool | Documented capabilities | Stresswire direction |
| --- | --- | --- |
| [Toxiproxy](https://github.com/Shopify/toxiproxy) | TCP proxy with network condition simulation | Target HTTP operations using methods and paths and record the selected fault with the outcome. |
| [WireMock](https://wiremock.org/docs/simulating-faults/) | HTTP stubbing, latency, and fault simulation | Start with a configured real dependency and selectively substitute outcomes while exercising the existing client. |
| [Envoy](https://www.envoyproxy.io/docs/envoy/latest/configuration/http/http_filters/fault_filter) | HTTP fault filter with delays and aborts | Focus on a local executable and a workflow for authoring, observing, and asserting resilience experiments. |

Future opportunities include reusable dependency profiles, scenario libraries, assertion templates, and portable reports for regression tracking.

## Success criteria

- A developer can reproduce the example offline after building and see both a genuine upstream failure and an injected failure attributed correctly.
- A team can version a scenario and reproduce its injection sequence under the documented sequential inputs.
- CI can gate on required assertions and retain evidence of observed dependency behaviour and application recovery.

## v0.2.0 resilience engine

The [completion plan](ROADMAP.md#v020-resilience-engine--developer-preview) covers verified case outcomes, dependency diagnostics and repeatable local experiments. The [Developer Preview notes](docs/release-notes-v0.2.0.md) describe what each case proves and how to upgrade existing suites.
