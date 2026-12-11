# Security

Stresswire is intended for authorised development and testing. The default listener is `127.0.0.1:8080`. Binding a non-loopback address explicitly exposes an unauthenticated HTTP endpoint. Limit access to trusted callers and environments with suitable network isolation.

## Trust boundaries

- Protect the YAML file and process launch arguments. The operator controls which destinations receive traffic and what synthetic responses are emitted. Do not store credentials in the upstream URL, route, identifier, or synthetic response.
- Outbound scheme, Host, and destination authority come from configuration. HTTP and HTTPS are supported. URL userinfo, query strings, and fragments on upstream URLs are rejected. Absolute-form requests, CONNECT, protocol upgrades, and ambiguous paths are rejected. Environment proxy settings are ignored.
- Configured hostnames are resolved by the operating system when new upstream connections are opened. DNS answers may change, and the proxy deliberately permits loopback and private addresses for local and test dependencies. Use trusted DNS or explicit addresses and restrict egress at the OS or network boundary if required. Configuring a reachable internal service grants clients access to that service through its route. Upstream services can also implement their own URL-fetching APIs. Path checks apply to one URL decoding pass. A configured upstream can apply further decoding or routing rules, so a Stresswire route is not an upstream authorisation boundary.
- The transport verifies HTTPS certificates against system trust roots. The loopback-facing listener speaks plain HTTP. Upstream redirects are returned unchanged for clients to handle, including redirects outside the configured route. The proxy makes no follow-up request for a redirect.
- Authorization and cookie headers needed for integration traffic may pass to the configured upstream. Request telemetry uses only allowlisted metadata. It excludes credentials, raw paths and queries, headers, bodies, and raw transport errors. The service route is operator-authored and must contain no secrets.
- Header sizes, handler concurrency, upstream connections, timeouts, config size, and synthetic body size are bounded. Data streams through the proxy without a total transfer-size quota. The concurrency cap covers admitted service requests. Idle inbound sockets are subject to server deadlines and host connection limits. HTTP parsing, kernel socket queues, and log retention remain subject to the host. A blocked log sink can delay handlers when synchronous request logging is enabled.
- There is no outbound telemetry exporter or persistent request history. Protect local logs and configure their retention in the environment where Stresswire runs.

## Management listener

Managed mode uses a separate numeric IPv4 or IPv6 loopback address. The management handler checks that the peer is loopback and that the HTTP Host exactly matches the bound authority, including its port. It ignores forwarded identity claims. This rejects browser traffic after a DNS rebinding attempt. The listener uses plaintext local HTTP and is designed for direct connections. Keep it off external interfaces, reverse proxies, tunnels and forwarded ports.

Every endpoint requires a bearer credential, including health, metrics and export. On first startup Stresswire generates 32 random bytes with Go's cryptographic random source and writes a lowercase hexadecimal token to a private regular file. By default the token resides beside the database. Existing tokens are reused and must be private. A custom `-token-file` is trusted startup input. On Windows protect it with filesystem ACLs. Protect the file, exclude state from Git, and avoid passing the credential in URLs, shell history, or process arguments. To rotate it, stop Stresswire, move the old token out of use, and restart to generate a new one.

Requests with Origin or Fetch Metadata headers are rejected and no CORS allow headers are sent. The API only accepts explicit bearer headers and does not issue browser cookies, which prevents ambient browser authentication for cross-site writes. The credential grants full local control. Any process able to read it can manage upstream destinations and fault responses. Access to the local account and its files remains the operator's responsibility.

Management bodies, headers, nesting depth, processing deadlines and concurrent requests are bounded. Invalid structured input and storage errors receive redacted explanations. Validation and import apply the same destination constraints as file mode. Export requires authentication and can contain operator-authored upstream addresses, match paths and synthetic bodies. The private SQLite catalog stores those configurations and a bounded revision log. It excludes traffic bodies, headers and credentials. See the [management API contract](docs/management-api.md), [configuration lifecycle](docs/configuration-lifecycle.md), and [persistence design](docs/persistence.md).

## Reporting vulnerabilities

Avoid publishing exploit details or credentials in an issue. Use the repository’s private vulnerability reporting channel if available. A dedicated disclosure channel is a public release requirement.
