# Screen inventory

This inventory describes information and actions available from the backend. It leaves page organization, styling and visual identity to C2.

| Screen | Backed data and actions | Boundary |
| --- | --- | --- |
| Overview | Process mode, uptime and revision. Services and enabled scenarios from the catalog. Process counts and short-term traffic from events or sampled counters. | No uptime percentage, application health score, recovery score or historical charts. |
| Services | List with limits and offsets. Create, edit and delete. Show name, route, upstream, timeout and active scenario derived from the scenario catalog. | A service has no dedicated health probe or traffic counter. |
| Service details | Read or replace a named service. Show its scenario relationships and filter retained traffic locally by service ID. | Deletion blocks while any scenario references the service. No endpoint for per-service historical traffic. |
| Scenarios | List definitions with active state, projected target service, seed and rules. Create, delete, activate or deactivate. | Active state is durable. One active scenario per service. No schedules or orchestration. |
| Scenario editor | Full replacement for an existing name. Ordered rule list, exact method/path or wildcards, fault-specific fields, probability and optional seed. | There is no dry-run or per-rule preview endpoint. Invalid edits return catalog validation errors. |
| Live traffic | Read a bounded polling page or listen to SSE. Filter loaded events by service, outcome, method or fault on the client. Handle resume, reset and retention gap. | The ring contains both traffic and configuration events. There is no server-side filtering or persistent request history. |
| Request event details | Present the original redacted completion, its revision, request ID, optional identifiers/fault, status, timestamps, durations and genuine upstream-error flag. | No raw URL, query, header, body, traces or independent single-event lookup. Preserve selected detail only as a local copy. |
| Configuration revisions | Cursor-paginated revision IDs, timestamps, actions and optional resource identifiers. | Up to 256 revision summaries. No historical catalog or rollback. |
| YAML import and export | Validate YAML, preview the user's local file if desired, import with current ETag, download the effective catalog as YAML. | Import replaces the catalog. Server flags and mismatched startup values require restart. |
| Settings | Read proxy server and logging values from configuration. Show executable and API version, process identity, and browser session end action. | Listener/database/auth settings are launch configuration. No write-settings API, account settings, token display, or user management. |
| Connection and authentication | Operator bootstrap guide, redemption, expiry, logout and reconnect states. | Browser credentials live only in tab memory. Operator token access stays in the terminal. |

See the [interaction states](interaction-states.md) and [fixture responses](synthetic-fixtures.json).
