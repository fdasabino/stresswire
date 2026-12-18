# Application fallback during an AI provider rate limit

Stresswire injects HTTP 429 with a Retry-After value on a scoped provider request. The application returns a defined fallback, then resumes its synthetic live reply. No model or external provider is called.

The Node.js and TypeScript fixture starts a local application and provider. The application calls the provider through the fixed Stresswire route. The runner injects the fault only on requests carrying the current step’s capability.

GET `/answer` calls `/provider/generate`. The [TypeScript handler](server.ts) reads `headersDistinct`, forwards a single value and bounds the provider call with a 200 ms abort signal. The proxy injects 429 with `Retry-After: 2`.

## Run the fixture

Use Node.js 26 (CI uses 26.15.0) with direct TypeScript execution. First, [install v0.4.0](../../docs/install.md). From the repository root in the POSIX installation shell, the following command starts the app and provider, runs the test and stops both processes.

```sh
reports=$(mktemp -d)
sh examples/ci/run.sh ai-fallback "$reports"
```

Check exit 0 and inspect `$reports/ai-fallback.json` and `$reports/ai-fallback.xml`. Expect HTTP 200 with `live` → `fallback` → `live`. Check `fault_injected` for `rate_limit` on `provider` and the final `recovered` assertion. The fixture falls back on a non-200 response. It makes no claim about retry timing or parsing the hint.

This [suite](suite.yaml) retains **legacy** intent. For a verified case, use a separate copy with `intent: verified`. Keep the final JSON assertion alongside [`recovered`](../../docs/resilience-testing.md#what-recovered-proves). The response field checks what the app returned. Restored communication alone can include a dependency 404. [Integration and validation guide](../../docs/integration-recipes.md)

## Run manually

For fixed ports, keep 8080, 8091 and 8092 free. In one terminal run the following.

```sh
node examples/ai-fallback/server.ts http://127.0.0.1:8080/provider/generate 8091 8092
```

In the installation terminal run the standalone test. JSON goes to stdout. Stop the fixture with Ctrl+C afterward.

```sh
"$STRESSWIRE_BINARY" test --config examples/ai-fallback/stresswire.yaml \
  --targets examples/ai-fallback/targets.yaml --suite-file examples/ai-fallback/suite.yaml
```
