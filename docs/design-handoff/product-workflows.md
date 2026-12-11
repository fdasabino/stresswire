# Product workflows

## Connect and establish trust

The local operator starts managed mode and opens the numeric loopback application URL. The application explains how to issue an operator code from the terminal. The operator pastes the one-time code to establish a 30-minute browser session. The application can present the session expiry time and an explicit sign-out action. An expired or revoked tab requires a new code. A full reload also requires a new code. A CLI bearer remains available for scripts and operator-wide revocation.

## Add a dependency and route traffic

1. Read the current catalog ETag and create a named service with a unique route, explicit HTTP or HTTPS upstream, and optional timeout.
2. Point the application under test at the proxy's service route. The management listener address is separate.
3. Check live completion events for that service. The engine provides request metadata and fault outcomes. It has no separate upstream connection test operation.
4. Edit a service by replacing its definition at the same identifier. Deletion requires moving or removing referencing scenarios first.

## Exercise an application under failure

1. Create a scenario for a configured service. Define ordered rules using exact method and decoded service-relative path, or wildcard matches. Select a supported fault and probability.
2. Save the definition. Activate it when ready, or set enabled on creation or replacement. The service can have one enabled scenario at a time.
3. Exercise the dependency from the application under test. Inspect live request events. An injected latency can precede a real upstream failure.
4. Deactivate the scenario and keep its rules for reuse. Concurrent edits require rereading the catalog and reconciling changes before submitting a fresh ETag.

## Bring or take configuration

Select a YAML document and validate it. Show semantic validation errors before applying it. Import is a full catalog replacement and requires the current ETag. Supplied server and logging values must agree with startup settings. Export downloads portable YAML containing effective settings and current resources. Revision history displays bounded change metadata. Previous configuration snapshots and automatic rollback are unavailable.

## Observe traffic

Fetch status, counters, catalog and retained history for context, then subscribe to SSE. Distinguish connecting, live, reconnecting, retention loss, process reset and session expiry. Recent events are a bounded process-local view. Counters survive an event gap and reset on process restart. Use [the data dictionary](data-dictionary.md) for rate and chart semantics.

See the [screen inventory](screen-inventory.md), [interaction states](interaction-states.md), and [API contract](frontend-api-contract.md).
