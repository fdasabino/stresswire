---
name: stresswire-security
description: Review Stresswire destination control, TLS, trust boundaries, resource bounds, and telemetry privacy. Use for changes to request parsing, config decoding, upstream access, or logged data.
---

# Stresswire security

## Activation

Use for listener and transport configuration, URL or path parsing, forwarded metadata, YAML schema, resource bounds, log fields, and dependency changes.

## Work

- Separate trusted operator configuration from untrusted input. Audit every new operand of URL rewriting and dialling. Keep DNS and private destinations supported under the documented trust model. Keep TLS certificate verification enabled and redirect handling explicit.
- Keep request telemetry allowlisted. Use synthetic markers in paths, queries, bodies, authorization, cookies, custom methods, and transport failures to prove sensitive input never appears in logs.
- Check body streaming, header limits, timeout propagation, bounded concurrency, and failure semantics. Update the threat model when exposure, data retention, or privileges change.
- Follow the [threat model](../../../SECURITY.md), [configuration contract](../../../docs/configuration.md), and [Go security guidance](https://go.dev/doc/security/best-practices).

## Verification

Run `make test-unit test-integration test-race fuzz vuln`. For destination changes, verify fixed outbound Host, no proxy-environment bypass, no redirect follow-up, and TLS rejection of untrusted peers. For telemetry changes, assert injected and upstream outcomes remain distinguishable and sensitive markers are absent.
