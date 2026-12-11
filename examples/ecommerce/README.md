# Checkout during a payment provider outage

Checkout should return a controlled 503 when payment authorization is unavailable, then resume after the dependency recovers. The fixture models availability only. It creates no orders and processes no charges.

The Go fixture starts a local application and provider. The application calls the provider through the fixed Stresswire route. The runner injects the fault only on requests carrying the current step’s capability.

Start the application and dependency in one terminal.

```sh
go run ./examples/ecommerce http://127.0.0.1:8080/payments/authorize 127.0.0.1:8091 127.0.0.1:8092
```

In another terminal, build Stresswire and execute the suite.

```sh
make build
./bin/stresswire test --config examples/ecommerce/stresswire.yaml \
  --targets examples/ecommerce/targets.yaml --suite-file examples/ecommerce/suite.yaml
```

Expected exit code is 0. The suite verifies a normal baseline, an injected fault with the expected application response and duration, and a live response after restoration. The [integration recipes](../../docs/integration-recipes.md) explain request-scoped capability forwarding.
