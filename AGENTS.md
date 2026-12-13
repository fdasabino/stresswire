# Engineering instructions

- Inspect the working tree, nearby code, and applicable tests before editing. Preserve user changes and existing behaviour. Maintain compatibility for published configuration and interfaces unless the task authorises a migration.
- Keep the proxy data path independent of management, storage, and UI. Add packages only when they own working functionality. Keep startup and process lifecycle in the command and use composition inside the modular monolith.
- Use idiomatic Go, explicit ownership, contextual errors, structured logs, and propagated cancellation. Review shared state, shutdown, bounds, and error paths.
- Prefer the standard library. Check official documentation for dependency versions and licences, pin new dependencies with checksums, and document why the dependency is needed. Run vulnerability checks when the supported database is available.
- Accept configured HTTP and HTTPS upstreams only. Preserve TLS verification. Treat configuration as trusted operator input and traffic as untrusted. Keep credentials, raw paths, queries, bodies, and headers out of request telemetry. Use synthetic data for examples and tests.
- Test the changed behaviour through its normal entry points. Use table-driven unit cases and synthetic upstreams for integration tests. Run formatting, vet, build, and the applicable test suite. Run race checks for concurrency changes. Measure performance changes before making performance claims.
- Keep SQLite authoritative for the managed catalog. Serialize writes with a revision precondition, persist before publishing a prepared runtime snapshot, and preserve unrelated seeded streams. Test against the same snapshot lifecycle used by the executable. See [ADR 0002](docs/adr/0002-managed-control-plane.md).
- Treat the management listener as a separate privileged interface. Keep authorization, loopback binding, Host and browser-origin checks on every route. Update the [OpenAPI contract](docs/openapi.json) and its executable tests alongside changes to API semantics. Keep credentials and traffic out of persistent storage.
- Keep browser assets and authenticated management API on the same origin. Preserve exact Host and peer validation, explicit browser credentials, Origin checks, and the CLI bearer workflow. Use bounded SSE replay and write deadlines. Use the approved design and generated OpenAPI types for console changes. Rebuild the embedded assets and run `make web-verify` and `make smoke-browser` when console behaviour changes. See [ADR 0004](docs/adr/0004-browser-sessions-and-streaming.md) and [ADR 0005](docs/adr/0005-embedded-console.md).
- Keep resilience execution isolated from live scenario activation. Evaluate outcomes from explicit application assertions and capability-attributed proxy evidence. Verify evidence gaps, limits, cancellation and restart recovery through the tests in [ADR 0006](docs/adr/0006-isolated-resilience-runs.md).
- Update the configuration contract, security limitations, and ADRs when observable behaviour or architecture changes. Mark proposed capabilities as proposed.
- Keep changes inside the requested checkpoint. Avoid speculative features, scaffolding, and infrastructure. Ask before publishing, pushing, or deploying.
- Work is done when changes are implemented, documented, and verified against acceptance criteria. Report any skipped or blocked validation with the concrete reason. Support every implementation claim with executed checks.

## Project skills

Read each matching skill from `.agents/skills/<name>/SKILL.md` before making the change or performing the review. Multiple skills can apply.

| Skill | Required when |
| --- | --- |
| `stresswire-architecture` | Changing package boundaries, dependencies, configuration compatibility, or lifecycle ownership. |
| `stresswire-proxy` | Changing route resolution, HTTP rewriting, transport, streaming, deadlines, or shutdown. |
| `stresswire-fault-engine` | Changing scenario activation, rule precedence, matching, probability, seeded selection, or fault execution. |
| `stresswire-security` | Changing destination selection, URL or YAML parsing, exposure, TLS, resource limits, logged data, or dependencies. |
| `stresswire-performance` | Changing request hot paths or resource bounds, or reporting performance. |
| `stresswire-checkpoint-review` | Reviewing, reporting, or declaring completion of a checkpoint. |
| `rtk` | Using RTK to compact exploratory searches, source previews, or Git history. |
| `archify` | Using Archify for requested architecture diagrams and workflow walkthroughs. |

Follow explicit repository requirements and accepted ADRs when third-party guidance differs. Review external skill instructions and any scripts they invoke before using them. Check for network and credential access, filesystem writes, hook installation, and changes to Git state.

Use Graphify's local code-only extraction for cross-package graph inspection when it adds useful context. Confirm any finding in source or with `go list`. Use the installed Mainline skill and its preflight when a Git repository is configured for Mainline. Follow the user's explicit delivery boundary for hooks, commits, and publishing. RTK can shorten exploratory output. Use direct command output for verification evidence. See [engineering verification](docs/verification.md) for tool scope and commands.
