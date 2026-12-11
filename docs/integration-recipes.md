# Forward the test context from the application

The resilience runner sends a per-step capability in `X-Stresswire-Test-Context` to an allowlisted application. Pass one copy of the incoming header on relevant calls to a configured Stresswire dependency route. The proxy consumes it before forwarding ordinary traffic to the dependency. If the application does not propagate it, relevant proxy assertions can be inconclusive. The application’s own status and body assertions still describe its actual response.

Keep the destination fixed in application startup configuration. Never select it from the incoming request or copy all inbound headers. Reject duplicates by omitting the header when more than one value arrives. Keep the token in request-local memory. Do not retain it in a shared HTTP client, environment variable, cache, database, or background task. Apply an outbound timeout and reject redirects so the token cannot reach a different authority. Avoid printing the header in logs, traces and error responses.

## Go

The checkout fixture uses `incoming.Header.Values` and constructs a new request with the current context and the configured payment URL. Its shared `http.Client` has no request credentials, disables redirects, and reuses the configured transport. The account example similarly propagates the current capability on each bounded retry. [Checkout source](../examples/ecommerce/main.go), [banking source](../examples/resilience/main.go)

## Node.js and TypeScript

The AI fallback fixture reads `request.headersDistinct`. The handler constructs a fresh headers object and calls `http.get` with the configured provider route. The fixed client call uses an abort timeout and does not follow redirects. An incoming request with no token leaves the outbound header absent. Run the TypeScript fixture with the repository’s supported Node version. [TypeScript source](../examples/ai-fallback/server.ts), [fixture instructions](../examples/ai-fallback/README.md)

## Python

The account fixture reads `self.headers.get_all` inside the request handler, then creates a local header map. Its standard-library `HTTPConnection` connects to the configured proxy address with a socket timeout. JSON reading is bounded, redirects are not followed, and the connection is closed for each call. The threaded server handles overlapping application requests independently. [Python source](../examples/fintech/server.py), [fixture instructions](../examples/fintech/README.md)

## Verify locally

```sh
make smoke-cli
```

The check runs each fixture through the real CLI and inspects the reports for scoped fault injection and recovery. The propagation check sends overlapping requests with two distinct synthetic values, no value, and duplicate values. Its fixed-route fixture checks which headers arrived, then verifies that a later ordinary request carries no credential. These local tests exercise request-scoped handling in each example. The fixtures and dependencies belong on a trusted test network. They cannot establish that an application carries the capability on downstream calls outside the routes or code paths exercised by its tests.
