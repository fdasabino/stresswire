---
name: stresswire-fault-engine
description: Change Stresswire scenario activation, rule precedence, probability, seeded selection, or fault execution while preserving their documented contract.
---

# Stresswire fault engine

## Activation

Use for changes to scenario validation, method or path matching, fault selection, synthetic responses, or injected latency.

## Work

- Select the single enabled scenario for a resolved service and use the first matching rule. Keep probability misses terminal and ensure 0 and 1 consume no random draws.
- Keep seeded RNG state scoped to a scenario and serialise access to the stream. Reproduce decisions using the same sequential inputs and fresh scenario state. For concurrent inputs, assert allowed outcomes and counters.
- Set fault metadata when a decision is applied. Synthetic responses short-circuit transport. Latency uses the request context, and telemetry can record latency together with an actual upstream failure.
- Keep the [fault schema](../../../docs/configuration.md#faults) and [request lifecycle](../../../ARCHITECTURE.md) aligned.

## Verification

Run `make test-unit test-integration test-race`. Check first-match misses, scenario disabled and unmatched cases, probability boundaries, and a fixed ordered seeded sequence. Assert synthetic responses contact the upstream zero times and cancelled delay leaves it untouched. Add a benchmark sample using `make benchmark` if evaluation or synchronization changes.
