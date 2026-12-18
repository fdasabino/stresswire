# Account balance after an invalid banking response

The last known balance remains available when the provider reply cannot be parsed. The test checks the fallback and verifies that the application resumes returning a live balance after restoration.

The Python fixture starts a local application and provider. The application calls the provider through the fixed Stresswire route. The runner injects the fault only on requests carrying the current step’s capability.

GET `/balance` calls `/bank/ledger`. The [Python handler](server.py) uses `get_all`, a per-request header map and a 200 ms socket timeout. It reads at most 1024 bytes and closes the connection in `finally`.

## Run the fixture

Use Python 3 (tested on 3.9.6) with the standard library. First, [install v0.4.0](../../docs/install.md). From the repository root in the POSIX installation shell, the following command starts the app and provider, runs the test and stops both processes.

```sh
reports=$(mktemp -d)
sh examples/ci/run.sh fintech "$reports"
```

Check exit 0 and inspect `$reports/fintech.json` and `$reports/fintech.xml`. Expect HTTP 200 with `live` → `fallback` → `live`. The proxy injects `malformed_json` even though the dependency status is 200. The suite checks mode and recovery. To require the cached amount as well, add an explicit `json_equals` assertion for `/balance` in your own copy.

This [suite](suite.yaml) retains **legacy** intent. For a verified case, use a separate copy with `intent: verified`. Keep the final JSON assertion alongside [`recovered`](../../docs/resilience-testing.md#what-recovered-proves). The response field checks what the app returned. Restored communication alone can include a dependency 404. [Integration and validation guide](../../docs/integration-recipes.md)

## Run manually

For fixed ports, keep 8080, 8091 and 8092 free. In one terminal run the following.

```sh
python3 examples/fintech/server.py http://127.0.0.1:8080/bank/ledger 8091 8092
```

In the installation terminal run the standalone test. JSON goes to stdout. Stop the fixture with Ctrl+C afterward. Python may print `KeyboardInterrupt` when the manual server stops. Check the test exit in the other terminal.

```sh
"$STRESSWIRE_BINARY" test --config examples/fintech/stresswire.yaml \
  --targets examples/fintech/targets.yaml --suite-file examples/fintech/suite.yaml
```
