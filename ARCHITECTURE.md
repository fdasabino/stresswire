# Stresswire architecture

Stresswire runs as one Go executable. File mode loads routes and scenarios from YAML at startup. Managed mode adds a separate loopback API, SQLite catalog and embedded browser console. The resilience runner invokes the application under test and uses scoped proxy observations to evaluate the suite. The sections below document how those parts fit together.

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

## Checkpoint B

Managed mode adds a dedicated control plane while retaining the file-mode request flow above. The listeners share process lifecycle and telemetry. The proxy consumes validated runtime snapshots through an atomic pointer and does no management HTTP or SQLite work.

| Package | Responsibility |
| --- | --- |
| `internal/management` | Loopback bearer-authenticated HTTP handlers, request limits, catalog resources and event queries. |
| `internal/control` | Catalog ownership, config validation, write serialization, snapshot preparation and publication. |
| `internal/storage` | SQLite connection ownership, migrations, catalog transactions and bounded revision metadata. |
| `internal/httpserver` | Shared listener drain and redacted server error logging. |
| `internal/telemetry` | Process counters and optional bounded recent-event retention consumed by management. |

```mermaid
flowchart LR
    Client["Application"] --> Proxy["Proxy listener"]
    Operator["Local operator"] --> API["Management listener"]
    API --> Control["Configuration controller"]
    Control --> DB["SQLite catalog"]
    Control -->|"Publish validated revision"| Snapshot["Atomic snapshot"]
    Snapshot -->|"One load per request"| Proxy
    Proxy --> Upstream["Configured HTTP / HTTPS upstream"]
    Control --> Events["Recent events"]
    Proxy --> Events
    Events -->|"Bounded read"| API
```

An accepted change validates a complete catalog and prepares the next snapshot, then commits the SQLite transaction before publishing. The proxy and management views are published immediately afterward. In-flight requests finish with their captured revision. The shared transport and counters survive publication. Active seeded scenarios preserve their random streams across unrelated changes. See [configuration publication](docs/configuration-lifecycle.md), [storage and migrations](docs/persistence.md), and [recent events](docs/event-model.md).

## Checkpoint C1

The management listener serves the embedded React application under `/app/`. CLI authentication remains available. The same-origin app redeems a one-time operator code and sends a short-lived session credential from tab memory. The management package owns authorization, asset delivery and session expiry. The SQLite schema and data plane are unchanged. See [ADR 0004](docs/adr/0004-browser-sessions-and-streaming.md) and [browser authentication](docs/browser-integration.md).

The same event ring supports HTTP polling and authenticated SSE. Each stream has its own request lifecycle and reads bounded copies of retained entries. Process IDs distinguish restarts from gaps in sequence retention. Stream admission and socket write deadlines isolate slow clients from both proxy traffic and short management operations. See the [SSE protocol](docs/event-stream.md) and [event model](docs/event-model.md).

## Checkpoint C2

The React application uses TypeScript definitions generated from OpenAPI and is built with Vite and Tailwind CSS. Its browser tab loads a configuration catalog, polls process counters, and keeps up to 1,024 redacted SSE entries in memory. The app shell uses no-store caching, and hashed assets use immutable caching. Ordinary Go builds embed the reviewed build output already in the repository. See the [design handoff](docs/design-handoff/screen-inventory.md) and [asset delivery ADR](docs/adr/0005-embedded-console.md). Telemetry fields can map to OpenTelemetry HTTP attributes and counters when instrumentation is needed. Export will require explicit configuration.


## Checkpoint D

The resilience runner owns execution and typed assertion evaluation. Managed startup supplies a fixed application target allowlist. The management package accepts authorized suite edits and run admissions. Storage persists revisioned definitions and bounded redacted run reports. The Checkpoint D2 console uses the same management API to edit suites, run saved tests and inspect persisted evidence.

```mermaid
flowchart LR
    API[Management API] --> RUN[Resilience runner]
    API --> DB[(SQLite)]
    RUN --> DB
    RUN --> AUT[Application under test]
    AUT --> PROXY[Proxy]
    PROXY --> DEP[Configured dependency]
    PROXY --> OBS[Bounded step observations]
    OBS --> RUN
```

The runner captures a catalog revision and compiles private test snapshots. A short-lived context credential establishes attribution and selects a private snapshot on proxy calls. The proxy consumes the credential and captures allowlisted completion facts. The main catalog remains owned by the control plane. The runner evaluates application and dependency evidence independently and publishes redacted lifecycle hints to the public event ring. [ADR 0006](docs/adr/0006-isolated-resilience-runs.md)

## Checkpoint E

The CLI dispatches commands under `cmd/stresswire`. File and managed startup use the existing server entry point. Connecting commands use the authenticated loopback API.

Standalone tests compose the existing proxy listener, control plane, SQLite store and resilience runner in one process. A private temporary catalog is separate from all managed instances. The CLI loads a validated catalog and suite, starts the proxy, waits on the existing durable run record, drains the runner and listener, then removes temporary state. It writes the existing JSON report and an XML projection for CI. Managed tests use a saved suite revision and report from the selected instance. [ADR 0007](docs/adr/0007-command-line-and-headless-tests.md)

## Checkpoint F

Each proxy handler shares a bounded pool of cleared 32 KiB response buffers across configuration snapshots. The standard library still owns response copying and streaming. The management listener preserves exact loopback Host, peer and browser-Origin checks. SQLite validates regular private database and sidecar files before opening the catalog. See [performance evaluation](docs/performance-report.md) and [security review](docs/security-review.md).
