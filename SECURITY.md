# Security

Stresswire is intended for authorised development and testing. The default listener is `127.0.0.1:8080`. Binding a non-loopback address explicitly exposes an unauthenticated HTTP endpoint. Limit access to trusted callers and environments with suitable network isolation.

## Trust boundaries

- Protect the YAML file and process launch arguments. The operator controls which destinations receive traffic and what synthetic responses are emitted. Do not store credentials in the upstream URL, route, identifier, or synthetic response.
- Outbound scheme, Host, and destination authority come from configuration. HTTP and HTTPS are supported. URL userinfo, query strings, and fragments on upstream URLs are rejected. Absolute-form requests, CONNECT, protocol upgrades, and ambiguous paths are rejected. Environment proxy settings are ignored.
- Configured hostnames are resolved by the operating system when new upstream connections are opened. DNS answers may change, and the proxy deliberately permits loopback and private addresses for local and test dependencies. Use trusted DNS or explicit addresses and restrict egress at the OS or network boundary if required. Configuring a reachable internal service grants clients access to that service through its route. Upstream services can also implement their own URL-fetching APIs. Path checks apply to one URL decoding pass. A configured upstream can apply further decoding or routing rules, so a Stresswire route is not an upstream authorisation boundary.
- The transport verifies HTTPS certificates against system trust roots. The loopback-facing listener speaks plain HTTP. Upstream redirects are returned unchanged for clients to handle, including redirects outside the configured route. The proxy makes no follow-up request for a redirect.
- Authorization and cookie headers needed for integration traffic may pass to the configured upstream. Request telemetry uses only allowlisted metadata. It excludes credentials, raw paths and queries, headers, bodies, and raw transport errors. The service route is operator-authored and must contain no secrets.
- Header sizes, handler concurrency, upstream connections, timeouts, config size, and synthetic body size are bounded. Data streams through the proxy without a total transfer-size quota. The concurrency cap covers admitted service requests. Idle inbound sockets are subject to server deadlines and host connection limits. HTTP parsing, kernel socket queues, and log retention remain subject to the host. A blocked log sink can delay handlers.
- There is no outbound telemetry exporter or persistent request history. Protect local logs and configure their retention in the environment where Stresswire runs.

## Reporting vulnerabilities

Avoid publishing exploit details or credentials in an issue. Use the repository’s private vulnerability reporting channel if available. A dedicated disclosure channel is a public release requirement.
