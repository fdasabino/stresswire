---
name: stresswire-performance
description: Measure Stresswire hot paths and resource behaviour. Use for proxy throughput, allocation, contention, telemetry overhead, benchmark results, or the synthetic load workload.
---

# Stresswire performance

## Activation

Use when changing forwarding, rule evaluation, selection synchronization, request logging, or resource ceilings, and when reporting performance numbers.

## Work

- Start from the existing benchmarks and the asserted workload. Identify whether a measurement exercises the network forwarding path or in-process evaluation. Report logging mode and request mix.
- Measure before and after with the same Go version, hardware, parallelism and benchmark settings when comparing changes. Capture ns/op, bytes/op, allocations/op, and operations per second when meaningful. Distinguish workload percentiles from Go benchmark mean times.
- Confirm successful responses and counter totals throughout. Preserve streaming, cancellation, and plausible memory bounds when optimizing.
- Follow [the verification workflow](../../../docs/verification.md) and [Go benchmark documentation](https://pkg.go.dev/testing#hdr-Benchmarks).

## Verification

Run `make workload benchmark` and `make test-race`. Retain raw output for at least 10,000 asserted integration requests and record the Go version, OS, CPU, fixture, sample count, and observed metrics. Report variability or any incomplete workload.
