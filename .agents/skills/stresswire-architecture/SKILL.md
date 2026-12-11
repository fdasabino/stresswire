---
name: stresswire-architecture
description: Guide Stresswire changes to module boundaries, startup configuration, dependencies, and request lifecycle. Use when proposing an ADR, adding a package, or changing ownership or configuration compatibility.
---

# Stresswire architecture

## Activation

Use when a change crosses package boundaries, adds a dependency, changes configuration compatibility, or changes ownership of request lifecycle state.

## Work

- Trace the public entry point from `cmd/stresswire` through config to the proxy. Use `go list -f '{{.ImportPath}} {{join .Imports " "}}' ./...` to check changes in dependency direction.
- Keep request processing independent of management, storage, and UI. Publish only validated configuration to traffic handlers. Define defaults and configuration migration in the same patch as a schema change.
- Keep shutdown ownership at the listener and transport boundary. Identify the owner of every new worker, context, queue, and resource, and show how it terminates. Use an ADR when an externally visible contract or significant dependency changes.
- Apply the [architecture](../../../ARCHITECTURE.md), [roadmap](../../../ROADMAP.md), [explicit-proxy ADR](../../../docs/adr/0001-explicit-proxy.md), and [configuration reference](../../../docs/configuration.md).

## Verification

Run `make lint test build`. Show the package dependency direction if it changed. For a configuration change, verify a previously valid fixture, a new valid fixture, and a rejection that names the invalid field. For a lifecycle change, verify shutdown and run `make test-race`.
