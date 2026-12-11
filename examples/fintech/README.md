# Account balance after an invalid banking response

The last known balance remains available when the provider reply cannot be parsed. The test checks the fallback and verifies that the application resumes returning a live balance after restoration.

The Python fixture starts a local application and provider. The application calls the provider through the fixed Stresswire route. The runner injects the fault only on requests carrying the current step’s capability.

Start the application and dependency in one terminal.

```sh
python3 examples/fintech/server.py http://127.0.0.1:8080/bank/ledger 8091 8092
```

In another terminal, build Stresswire and execute the suite.

```sh
make build
./bin/stresswire test --config examples/fintech/stresswire.yaml \
  --targets examples/fintech/targets.yaml --suite-file examples/fintech/suite.yaml
```

Expected exit code is 0. The suite verifies a normal baseline, an injected fault with the expected application response and duration, and a live response after restoration. The [integration recipes](../../docs/integration-recipes.md) explain request-scoped capability forwarding.
