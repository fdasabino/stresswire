# Changelog

## [v0.4.0 · Developer Preview](docs/release-notes-v0.4.0.md) · 17 December 2026

Run a self-contained banking experiment with `stresswire demo`, inspect its evidence with `--console` and export JSON or JUnit reports. This preview adds installation and integration guides, a packaged GitHub Actions example and stronger verification of native archives and licence inventories. [Publication record](docs/release-publication-v0.4.0.md)

## [v0.3.0 · Developer Preview](docs/release-notes-v0.3.0.md) · 17 December 2026

The embedded console gained guided onboarding and test authoring, authenticated report downloads, retained evidence lookup and accessible compact layouts.

## [v0.2.0 · Developer Preview](docs/release-publication-v0.2.0.md) · 14 December 2026

Verified cases now require evidence of the intended fault, application behaviour and recovery. Step diagnostics explain gaps in dependency evidence. The [release notes](docs/release-notes-v0.2.0.md) cover compatibility and three repeatable banking recipes.

## v0.1.0 · First developer preview

- Local HTTP reverse proxy for explicitly configured HTTP and HTTPS dependencies, with latency, HTTP errors, rate limits, replacement responses and malformed JSON.
- Versioned YAML and a managed mode with a local SQLite catalog, authenticated management API and embedded console.
- Standalone and managed resilience runs with isolated scenario activation, application assertions and dependency evidence scoped to each test.
- CLI and CI examples with distinct exit codes, JSON and JUnit reports, and example integrations in Go, Node.js/TypeScript and Python.
- CGO-free archives for macOS arm64 and Intel, Linux amd64 and arm64, and Windows amd64. The distribution includes SHA-256 checksums, SPDX inventories and licence notices.

See the [release notes](docs/release-notes-v0.1.0.md) and [platform matrix](docs/platform-compatibility.md) for scope and known limitations.
