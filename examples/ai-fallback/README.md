# Application fallback during an AI provider rate limit

A synthetic provider returns HTTP 429 and a Retry-After value while an application request is in scope. The application returns a defined fallback, then resumes its synthetic live reply. No model or external provider is called.

The Node.js and TypeScript fixture starts a local application and provider. The application calls the provider through the fixed Stresswire route. The runner injects the fault only on requests carrying the current step’s capability.

Start the application and dependency in one terminal.

```sh
node examples/ai-fallback/server.ts http://127.0.0.1:8080/provider/generate 8091 8092
```

In another terminal, build Stresswire and execute the suite.

```sh
make build
./bin/stresswire test --config examples/ai-fallback/stresswire.yaml \
  --targets examples/ai-fallback/targets.yaml --suite-file examples/ai-fallback/suite.yaml
```

Expected exit code is 0. The suite verifies a normal baseline, an injected fault with the expected application response and duration, and a live response after restoration. The [integration recipes](../../docs/integration-recipes.md) explain request-scoped capability forwarding.
