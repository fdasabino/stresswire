# ADR 0005 · Embed the compiled React console

Status: Accepted for Checkpoint C2

## Frontend build

The approved [console design](../design-handoff/screen-inventory.md) uses the C1 management and event contracts. Build it as a React 19.3.1 application using Vite 8.4.2, TypeScript 5.9.3 and Tailwind CSS 4.3.5. Keep variants and layout local to the console. Use browser history and an SVG chart with local event buckets. Bundle IBM Plex Sans and Mono for local rendering. [React 19.3](https://react.dev/blog/2026/09/09/react-19-3), [Vite 8.4.2](https://github.com/vitejs/vite/releases/tag/v8.4.2), [Tailwind CSS 4.3.5](https://github.com/tailwindlabs/tailwindcss/releases/tag/v4.3.5)

Pin the frontend build in the npm lockfile. Generate the TypeScript schema from `docs/openapi.json` with openapi-typescript 7.13.0. Require type checking and frontend tests, then compare generated types and Vite assets against the repository. Keep the emitted assets in Git so a Go-only build retains the complete executable. Vite compiles for the management base `/app/`. Go embeds the shell, notices and manifest-backed static assets, with immutable cache headers only for hashed assets. Ship third-party notices in the executable behind `/app/licenses.md`. [Vite manifest](https://vite.dev/guide/backend-integration.html), [OpenAPI TypeScript](https://openapi-ts.dev/introduction)

## Runtime behaviour

Retain C1 operator authentication and the browser exchange from [ADR 0004](0004-browser-sessions-and-streaming.md). The CSP adds same-origin style sheets and fonts. The UI holds its session in memory, uses explicit same-origin Authorization headers, and releases authenticated fetches on expiry and tab exit. Browser refresh requires another bootstrap code.

Load the validated catalog from `GET /config` with its ETag. Pin a revision for each edit or confirmation. A conflict leaves the local draft intact. After explicit review of the latest resource, the operator can keep the draft using the reviewed revision. YAML import always requires validation of the current text and a pinned revision. The API remains authoritative for all limits and mutation preconditions.

Seed the recent-event window through bounded polling, then consume one authenticated SSE stream per tab. Record an opaque cursor for reconnect. Batch updates to the UI and cap the retained array at 1,024 items. Process resets clear process and event state. Gaps identify missing sequences. Charts bucket retained completion timestamps in the last minute. Lifetime counters use the independent process metrics API.

Derive first-use guidance and service observations from the catalog and this same bounded window. Count a fault-free forwarded 2xx response only when its captured revision still applies to that service. Treat ambiguous history as historical and label interrupted streams as stale. No onboarding flags, upstream polling or additional storage are needed. The operator runs any synthetic GET explicitly outside the console.

## Guided authoring

Use the generated version 1 test case as the single in-memory draft for guided and advanced editing. Require an explicit [case intent](0006-isolated-resilience-runs.md#e1-case-intent-and-compatibility) for new cases and preserve existing intent on edit. Presets populate existing fields. The console sends the selected cases as a YAML flow document to the existing non-writing validation endpoint before confirmation. Saving and starting remain separate explicit operations with suite revision preconditions. A catalog revision change observed during confirmation requires fresh review. The admission API still captures the current catalog and does not pin it to the browser’s preview.

## Results and evidence

Read case intent, definition, state and step results from the persisted run. The summary endpoint omits intent, so the overview and paginated history use bounded detail reads. Show unavailable intent when the read fails. Only a retrieved historical case without an intent uses the legacy interpretation. Keep the aggregate run outcome separate from the selected case in mixed suites.

Display the [recorded assertions](0006-isolated-resilience-runs.md) independently of retained observation samples. Group diagnostic facts by code and show guidance only for codes present on the case. Keep sample size, captured completions, overflow and pending counts separate. The browser does not recompute verdicts or retrieve response contents.
