---
name: stresswire-proxy
description: Preserve Stresswire reverse proxy routing, forwarding, streaming, cancellation, and upstream error handling. Use when editing proxy code, transport settings, request deadlines, or request and response mappings.
---

# Stresswire proxy

## Activation

Use when changing service resolution, URL rewriting, the upstream transport, streaming, request deadlines, or server shutdown.

## Work

- Confirm routing uses the longest decoded segment-boundary prefix and that the escaped suffix and valid raw query survive forwarding. Keep tests for encoded safe separators in query values, base paths, and lookalike prefixes.
- Let the configured authority select scheme, destination, and Host. Keep `httputil.ReverseProxy` responsible for hop-by-hop fields and streaming. Audit any rewrite after hop-by-hop stripping.
- Trace cancellation from inbound request to delay and transport. Keep upstream timeout distinct from server socket timeouts. Distinguish cancellation, failed upstream calls, genuine 5xx responses, and errors after commitment. Preserve local-only structured outcome recording without leaking transport errors.
- Consult the [HTTP contract](../../../docs/configuration.md), [architecture](../../../ARCHITECTURE.md), and [ReverseProxy documentation](https://pkg.go.dev/net/http/httputil#ReverseProxy).

## Verification

Run `make test-unit test-integration test-race`. For changes to streaming or lifecycle, cover cancellation before headers and during an active response, and verify graceful drain. For a routing or transport change, prove the intended upstream received the request and a second synthetic destination received zero requests.
