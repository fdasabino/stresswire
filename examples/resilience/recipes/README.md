# Verified banking recipes

Run these examples from the repository root with Go 1.27.5 and a POSIX shell. Use the [installed v0.4.0 executable](../../../docs/install.md) with `STRESSWIRE_BINARY` set in this shell. For a source build, unset that variable and run `make build` first. All traffic stays on loopback and uses synthetic data.

```sh
reports=$(mktemp -d)
sh examples/ci/run.sh recipes "$reports"
cat "$reports/recipes.json"
cat "$reports/recipes.xml"
```

The [helper](../../ci/run.sh) starts the application and bank on ephemeral ports, fills in temporary copies of the [proxy configuration](stresswire.yaml) and [target allowlist](../targets.yaml), then runs the standalone CLI. It stops both fixtures on exit. The proxy uses port 13880 by default. Set `STRESSWIRE_CI_PROXY_PORT` to another free local port if needed. Reports are create-only. To run one case, use a fresh directory, for example `sh examples/ci/run.sh recipes "$reports/one" --case deadline`.

## What a pass establishes

Each [case](recipes.yaml) starts with an HTTP 200 live balance of 42 and an attributed bank response. The runner activates only its private scenario. The [application](../../../internal/banking/snapshot.go) forwards one incoming `X-Stresswire-Test-Context` value to the fixed proxy route `/bank/balance`. Stresswire consumes the value before calling the bank. Never log it, retain it between requests or forward it to other destinations.

During the fault the application must independently return HTTP 200, mode `fallback` and cached balance 40. The proxy must record the expected fault and exactly one attributed bank completion. After deactivation, [`recovered`](../../../docs/resilience-testing.md#what-recovered-proves) requires the earlier fault, a qualifying response from the same bank and application HTTP 200. A bank 404 can satisfy the communication check. Separate JSON assertions require live mode and balance 42.

| Case | Bank scenario | Additional application evidence |
| --- | --- | --- |
| `outage` | Synthetic HTTP 503 | Only a 503 selects reason `unavailable`. |
| `deadline` | Two seconds of latency, with a three-second proxy service timeout | The application's 300 ms bank deadline expires and selects `deadline`. The two-second runner request budget leaves room for the fallback. The proxy records cancelled latency before forwarding. |
| `rate-limit` | HTTP 429 with `Retry-After: 7` | The application reports `rate_limited` and parses the retry hint as seven seconds. It serves cached data immediately. |

The expected exit is 0. Check each JSON case for `intent: verified` and `state: passed`, and the run for `cleanup: released`. JUnit records matching `case.<id>.intent` and `case.<id>.outcome` properties with zero failures and errors.

## Negative controls

Run the [controls](controls.yaml) individually to see each exit code. Each directory receives `controls.json` and `controls.xml`.

```sh
sh examples/ci/run.sh controls "$reports/missing" --case missing-context
sh examples/ci/run.sh controls "$reports/status" --case wrong-status
sh examples/ci/run.sh controls "$reports/absent" --case absent-fault
```

| Case | CLI and JSON | JUnit and next check |
| --- | --- | --- |
| `missing-context` | 3, inconclusive | The active call deliberately omits the header and sees live data. The fault assertion has an inconclusive error. `no_correlated_service_requests` means zero attributed completions. Check route, propagation and observation window before inferring a cause. |
| `wrong-status` | 1, failed | One status failure. The app returned 200 while the test expected 503. Injection and recovery passed. Check the application contract separately from the bank status. |
| `absent-fault` | 1, failed | The fault assertion fails with `expected_fault_not_observed`. One bank call was forwarded. Check activation, rule match and probability. This control sets probability to zero. |

Without an established earlier fault, recovery remains inconclusive even with a healthy final call. JUnit records an additional error for that assertion. See the step diagnostics and CLI stderr for guidance. The JSON guidance list is a reference for all codes. [Report contract](../../../docs/reports.md)

## Repeatability and limits

For a source regression check, unset `STRESSWIRE_BINARY` and run `python3 tests/cli/recipes.py` after `make build` to check all six cases twice. Each invocation gets a fresh fixture, private run and output directory. The check compares outcomes, assertions, counts, fault observations and diagnostics, ignoring IDs and timing. It also checks listener release and reuse. This check is included in `make smoke-cli`.

All scenarios use seed 42. Probabilities zero and one consume no random draws. For fractional probabilities, reproduce the same ordered calls from fresh scenario state. Concurrent requests can acquire different draws. Counts cover only calls attributed within the step's observation window. They cannot establish retry identity, order or backoff timing. The deadline case checks the application's timeout decision and proxy cancellation without measuring an exact elapsed duration.
