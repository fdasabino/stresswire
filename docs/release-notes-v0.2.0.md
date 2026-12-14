# Stresswire v0.2.0 · Developer Preview

Stresswire now distinguishes a verified resilience result from a passing application check. Read the intent and outcome of each case. A passing suite can contain several kinds of evidence.

## What a pass means

- **Verified** (`intent: verified`). During the active step, Stresswire must observe the expected fault on the intended dependency and the application must meet its assertions. After deactivation, recovery requires an allowed application status and a completed, fault-free forward to the same dependency without an upstream error.
- **Application only** (`intent: application_only`). The case checks the application's response. A scenario is optional. A pass makes no claim about dependency fault delivery or recovery.
- **Legacy** (`intent: legacy` or omitted). Existing version 1 suites keep their original assertion rules. Historical reports retain their original meaning.

## Diagnosing missing evidence

Forward the step's test context only to the configured proxy route. CLI diagnostics, JSON, JUnit and the console distinguish missing attribution, an unexpected service, incomplete capture and an absent fault. Check routing, context propagation and the observation window when no calls are attributed. With complete evidence, a forwarded call can disprove the expected fault. Missing evidence can leave a case inconclusive. An observed application assertion failure still fails the case.

## Try the recipes

From this revision's source checkout, run the [banking recipes](../examples/resilience/recipes/README.md) with the extracted executable.

```sh
export STRESSWIRE_BINARY=/absolute/path/to/stresswire
sh examples/ci/run.sh recipes "$(mktemp -d)"
python3 tests/cli/recipes.py
```

The synthetic application handles an HTTP 503 with cached data, cancels a delayed call at its deadline, and parses the seven-second retry hint on an HTTP 429. Each case checks recovery. The rate-limit example makes one call and serves cached data. It does not schedule a retry or demonstrate backoff. Counts cover only attributed completions within each window. They cannot establish retry identity or order. Concurrent calls can receive different assignments from a seeded scenario.

## Upgrading from v0.1.x

Verify the archive against `SHA256SUMS`, then confirm the version and revision with `stresswire version --json`. Keep your existing configuration and version 1 suites. To opt in to verification, pair `fault_injected` with an application assertion in the same active request and add `recovered` to the final verify step. Update report readers to accept optional intent and diagnostic fields. CLI exits remain 0 for pass, 1 for assertion failure and 3 for inconclusive evidence. See [suite definitions](resilience-testing.md) and [report formats](reports.md).

This Developer Preview is intended for local development and authorised testing.
