# Configuration ownership and publication

Stresswire has two explicit operating modes. With `start --config settings.yaml` alone, the YAML file is authoritative and all configuration takes effect at startup. With `start --db path/to/stresswire.db`, SQLite owns the services, scenarios, rules, and activation state. The optional YAML file supplies startup settings and seeds the catalog only if the database has no committed revision. Managed mode can start with an empty catalog. Unmatched traffic then receives 404 until a route is added.

Managed startup continues to decode any supplied YAML and validate startup settings. After the first committed revision it uses the stored catalog, even if the YAML contains a different catalog. To replace the catalog explicitly, submit the desired YAML to the authenticated import endpoint with the current configuration ETag. Validation and import use the same schema and compiler as file mode. Managed mode also checks that the catalog fits in a 1 MiB YAML export and can be represented as UTF-8 JSON.

| Setting | Owner in managed mode | How to change |
| --- | --- | --- |
| Service names, routes, upstream URLs, timeouts | SQLite catalog | Management CRUD or YAML import. The resource name stays fixed during a PUT. |
| Scenario names, service assignments, rules, seeds and activation | SQLite catalog | Management CRUD, activation, deactivation, or YAML import. |
| Proxy address, server timeouts, admission limit and log level | Startup YAML and defaults | Restart with the new settings. |
| Database path, management listener, credential file and per-request logging flag | Process flags and defaults | Restart with the new settings. |

Imports may omit `server` and `logging`. A supplied server mapping is resolved with the normal defaults and must equal the active server settings. A supplied logging level must equal the active level. The export includes effective proxy startup settings and the catalog. It omits process flags, credentials, revision history and traffic. An empty managed catalog can be reimported into managed mode. File mode still requires at least one service.

## Mutation order

1. Authenticate the operator, parse the bounded payload, and require a strong configuration ETag.
2. Enter the cancellable single-writer queue and compare the expected revision to the published revision.
3. Apply the edit to a copy of the catalog, validate the resulting full configuration, and prepare the next immutable runtime snapshot.
4. Commit the catalog, revision metadata and timestamps in one SQLite transaction.
5. Publish the data-plane snapshot with one atomic pointer store and publish the management view.
6. Record a redacted audit event and return the committed revision.

The database commit and in-memory publication occur in sequence. A normal rollback changes neither the published snapshot nor the persisted catalog. If a SQLite commit reports an error, the writer checks the durable revision before returning. It publishes a confirmed commit, retains the previous snapshot on a confirmed rollback, and stops both listeners if the outcome cannot be established. If the process crashes after commit and before publication, startup reconstructs the committed snapshot. If the client loses its response, read the current catalog and revision before deciding whether to retry.

Proxy handlers read one snapshot at entry. An in-flight request continues with the old route, destination, timeout, and scenario when a service is edited, moved, or deleted. New requests use the published revision. The management view is updated immediately after the proxy pointer, so a concurrent reader may briefly see the previous revision while a new proxy request has already captured the next revision. The outer HTTP response and audit event are independent of request completion order.

## Seeded state and counters

The shared transport, admission slots, process counters and recent-event ring survive catalog publication. An active scenario keeps its random stream across unrelated changes, including service route or timeout changes with the same scenario definition. Editing the scenario definition, changing its seed, or disabling and later re-enabling it starts a new stream. Old requests may finish with the rules and stream they captured. Restart reinitialises the process counters and all random streams. A fixed seed reproduces decisions for a controlled sequential workload under an unchanged definition. Concurrent scheduling can assign draws to different requests.

See the [management API](management-api.md), [persistence design](persistence.md), and [control-plane ADR](adr/0002-managed-control-plane.md).
