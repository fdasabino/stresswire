# Stresswire architecture

## Checkpoint A

Stresswire is a Go modular monolith with an inbound HTTP listener and an outbound HTTP/HTTPS transport. The local process boundary includes startup YAML and structured JSON logs. The caller opts in by changing its dependency base URL.

| Package | Responsibility |
| --- | --- |
| `cmd/stresswire` | Read configuration, initialise logging, listen, and handle process signals. |
| `internal/config` | Decode bounded YAML, apply defaults, validate cross-references, and produce startup configuration. |
| `internal/proxy` | Resolve services, establish deadlines, execute decisions, stream HTTP, and record outcomes. |
| `internal/rules` | Compile enabled scenarios and select a fault for an exact method and path. |
| `internal/faults` | Validate and execute pre-upstream fault definitions. |
| `internal/telemetry` | Record an allowlisted event and increment bounded process-local counters. |
| `internal/security` | Validate origin targets, configured destinations, and path safety. |

```mermaid
flowchart TD
    A["Receive request"] --> B["Validate target and resolve longest route"]
    B --> C["Set service deadline"]
    C --> D["Evaluate enabled scenario and first matching rule"]
    D --> E{"Inject on probability hit?"}
    E -->|Synthetic response| F["Write synthetic response"]
    E -->|Latency| G["Delay until elapsed or cancelled"]
    E -->|No| H["Stream request and response via configured upstream"]
    G -->|Elapsed| H
    B -->|Rejected or unrouted| I["Write local error"]
    G -->|Deadline or cancellation| I
    H --> J["Finish request and record outcome"]
    F --> J
    I --> J
```

The standard library handles hop-by-hop fields and streaming. The proxy fixes the scheme, authority, and outbound Host to the service URL and strips caller-supplied `Forwarded`, `X-Forwarded-*`, and `X-Real-IP` headers. It adds no client IP forwarding headers. Redirect responses are relayed unchanged. The service timeout starts before fault evaluation and bounds outbound work including response streaming, using the incoming context for cancellation. Server read and write deadlines cap socket I/O independently. After response headers are committed, a broken stream aborts the response. Before commitment, transport failures return 502 and deadlines return 504. Client cancellation does not trigger a replacement response.

Startup builds immutable routing and fault data. Each enabled scenario has an independently seeded generator protected by a mutex. The proxy shares a concurrency-safe transport, caps admitted service requests, and reuses upstream connections. Graceful shutdown closes the listener and drains active handlers within a configurable budget, then closes remaining connections.

Telemetry records safe request metadata, whether forwarding was attempted, upstream time to response headers or transport failure, any injected fault, and an outcome. Counters live for the process lifetime. Forwarded counts distinguish dispatch attempts from completed responses. Upstream errors count genuine 5xx responses, transport failures, upstream stream interruptions, and service deadlines after dispatch unless the downstream write has already failed. A genuine 4xx response is recorded as forwarded with its original status. A request can count as both forwarded and injected after latency. Status 0 means no final headers were committed. Structured events go to the configured local log stream. Neither HTTP status nor any proxy observation establishes whether the application recovered.

See [the configuration reference](docs/configuration.md), [the architectural decision](docs/adr/0001-explicit-proxy.md), and [the threat model](SECURITY.md).

## Proposed architecture

A management API will administer versioned configuration and validated snapshots. SQLite will store scenario definitions and other management state. Runtime configuration updates should publish complete snapshots atomically. Request processing will continue to run independently from storage and dashboard consumers.

A React, TypeScript, Vite, and Tailwind CSS application will consume the management API and bounded Server-Sent Events. Release builds should embed the frontend in the Go executable. Telemetry fields can map to OpenTelemetry HTTP attributes and counters when instrumentation is needed. Export will require explicit configuration.
