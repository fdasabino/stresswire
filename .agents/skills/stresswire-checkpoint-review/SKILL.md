---
name: stresswire-checkpoint-review
description: Audit Stresswire checkpoint acceptance against executed checks, documentation, and scope. Use before declaring a checkpoint complete or writing its completion report.
---

# Stresswire checkpoint review

## Activation

Use when reviewing a milestone, preparing its report, or confirming that a checkpoint can be marked complete.

## Work

- Map every acceptance criterion to an observed result or concrete blocker. Compare the README, configuration docs, threat model, roadmap, and implementation for drift.
- Review dependency versions against official sources and confirm the current checkpoint scope. Treat local CI equivalents and hosted workflow runs as distinct evidence.
- Check the documented example from the normal executable entry point and include a fault and a genuine upstream failure in observed telemetry.
- Consult the [roadmap](../../../ROADMAP.md), [verification workflow](../../../docs/verification.md), and [Checkpoint A report](../../../docs/checkpoint-a-report.md).

## Verification

Record the exit statuses for `make verify`, `make vuln`, and `make benchmark`, plus example commands and observed statuses. Include raw workload counts and benchmark environment. Mark any unrun command with its specific blocker. Use direct command output for evidence.
