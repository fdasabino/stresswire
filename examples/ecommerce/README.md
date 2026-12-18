# Checkout during a payment provider outage

Checkout should return a controlled 503 when payment authorization is unavailable, then resume after the dependency recovers. The fixture models availability only. It creates no orders and processes no charges.

The Go fixture starts a local application and provider. The application calls the provider through the fixed Stresswire route. The runner injects the fault only on requests carrying the current step’s capability.

GET `/checkout` calls `/payments/authorize`. The service strips `/payments` before matching `/authorize`. The [Go handler](main.go) forwards one context value on a new request with a 175 ms timeout and refuses redirects.

## Run the fixture

Use Go 1.27.5 and [install v0.4.0](../../docs/install.md). From the repository root in the POSIX installation shell, the following command starts the app and provider, runs the test and stops both processes.

```sh
reports=$(mktemp -d)
sh examples/ci/run.sh ecommerce "$reports"
```

Check exit 0 and inspect `$reports/ecommerce.json` and `$reports/ecommerce.xml`. Expect `ready` → HTTP 503 with `payment_unavailable` → `ready`. Look for `fault_injected` on `payments` and `recovered` on the final call. In your own checkout test, use a synthetic authorization endpoint without charge or order side effects.

This [suite](suite.yaml) retains **legacy** intent. For a verified case, use a separate copy with `intent: verified`. Keep the final JSON assertion alongside [`recovered`](../../docs/resilience-testing.md#what-recovered-proves). The response field checks what the app returned. Restored communication alone can include a dependency 404. [Integration and validation guide](../../docs/integration-recipes.md)

## Run manually

For fixed ports, keep 8080, 8091 and 8092 free. In one terminal run the following.

```sh
go run ./examples/ecommerce http://127.0.0.1:8080/payments/authorize 127.0.0.1:8091 127.0.0.1:8092
```

In the installation terminal run the standalone test. JSON goes to stdout. Stop the fixture with Ctrl+C afterward.

```sh
"$STRESSWIRE_BINARY" test --config examples/ecommerce/stresswire.yaml \
  --targets examples/ecommerce/targets.yaml --suite-file examples/ecommerce/suite.yaml
```
