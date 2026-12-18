# Connect your application

Use a disposable test environment with synthetic data. Pick one safe application endpoint and one dependency whose failure has a predictable fallback. The [first test](first-resilience-test.md) provides a working example for v0.4.0.

## Route one dependency

| Connection | Banking example | Your change |
| --- | --- | --- |
| Runner → app | [Target](../examples/resilience/targets.yaml) `account-application` at `http://127.0.0.1:8091`, GET `/snapshot` | Allowlist your application base URL. Put its request path in the suite. |
| App → Stresswire | `http://127.0.0.1:8080/bank/balance` | Save the original dependency URL and override this client only for the test. |
| Stresswire → dependency | [Service](../examples/resilience/recipes/stresswire.yaml) `bank` strips route `/bank` and forwards `/balance` to `http://127.0.0.1:8092` | Configure a trusted HTTP or HTTPS test upstream and keep TLS verification enabled. |

Use separate listeners. Keep the unauthenticated data proxy on loopback. Keep the privileged management interface separate. For a container, loopback means that container's network namespace. [Security boundaries](../SECURITY.md)

## Forward the test context from the application

The resilience runner sends a per-step capability in `X-Stresswire-Test-Context` to an allowlisted application. Pass one copy of the incoming header on relevant calls to a configured Stresswire dependency route. The proxy consumes it before forwarding ordinary traffic to the dependency. If the application does not propagate it, relevant proxy assertions can be inconclusive. The application’s own status and body assertions still describe its actual response.

Keep the destination fixed in application startup configuration. Never select it from the incoming request or copy all inbound headers. Reject duplicates by omitting the header when more than one value arrives. Keep the token in request-local memory. Do not retain it in a shared HTTP client, environment variable, cache, database, or background task. Apply an outbound timeout and reject redirects so the token cannot reach a different authority. Avoid printing the header in logs, traces and error responses.

## Go

The checkout fixture uses `incoming.Header.Values` and constructs a new request with the current context and the configured payment URL. Its shared `http.Client` has no request credentials, disables redirects, and reuses the configured transport. The account example similarly propagates the current capability on each bounded retry. [Checkout walkthrough](../examples/ecommerce/README.md), [banking source](../examples/resilience/main.go)

## Node.js and TypeScript

The AI fallback fixture reads `request.headersDistinct`. The handler constructs a fresh headers object and calls `http.get` with the configured provider route. The fixed client call uses an abort timeout and does not follow redirects. An incoming request with no token leaves the outbound header absent. Use Node.js 26 with direct TypeScript execution (CI uses 26.15.0). [TypeScript source](../examples/ai-fallback/server.ts), [fixture instructions](../examples/ai-fallback/README.md)

## Python

The account fixture reads `self.headers.get_all` inside the request handler, then creates a local header map. Its standard-library `HTTPConnection` connects to the configured proxy address with a socket timeout. JSON reading is bounded, redirects are not followed, and the connection is closed for each call. The threaded server handles overlapping application requests independently. [Python source](../examples/fintech/server.py), [fixture instructions](../examples/fintech/README.md)

## Author a verified case

Copy the [proxy catalog](../examples/resilience/recipes/stresswire.yaml), [target allowlist](../examples/resilience/targets.yaml) and [banking suite](../examples/resilience/recipes/recipes.yaml) to a private project as `stresswire.yaml`, `targets.yaml` and `suite.yaml`. Keep only the outage case and referenced scenario to start. Set `version: 1` on targets and suite only. Rename IDs consistently.

1. Choose an inactive scenario for your service. Match the method and **service-relative** path (GET `/balance` here). Use `http_error`, status 503 and probability 1. First matching rule wins. Use probability 0 for an absent-fault control. A seed cannot fix concurrent request order.
2. Set `intent: verified`. Check baseline application content and `dependency_received`. Activate in the suite. Leave live activation off.
3. Pair an application assertion with `fault_injected` for the intended service and fault in the same active request. An app may return 200 when its dependency received a synthetic 503. Set request counts only if your retry contract requires them.
4. Deactivate and verify live content plus `recovered` with allowed application statuses. Recovery needs the earlier attributed fault and a fault-free forward to the same dependency without upstream error. A dependency 404 can qualify. Use a separate assertion to distinguish a live response from a cached fallback. [What recovered proves](resilience-testing.md#what-recovered-proves)

For an existing legacy fixture, copy its three files instead and add `intent: verified` alongside the case ID in your private copy. Check that the assertions meet the rules above before validating. Keep the original suite intact.

The [guided editor](browser-integration.md#author-a-test-in-the-console) can author the same plan. See [assertion fields and limits](resilience-testing.md#definitions).

## Run locally

Start your app and test upstream. Keep the proxy port free. From the directory containing the three files, with the [installed binary](install.md) in the same POSIX shell, run the following. Substitute your case ID for `outage`.

```sh
"$STRESSWIRE_BINARY" validate --config stresswire.yaml --targets targets.yaml --suite-file suite.yaml
```

Validation checks references offline. After it passes, run the test with fresh destinations.

```sh
reports=$(mktemp -d)
"$STRESSWIRE_BINARY" test --config stresswire.yaml --targets targets.yaml --suite-file suite.yaml \
  --case outage --json "$reports/run.json" --junit "$reports/run.xml"
```

Capture the exit immediately. Check [case intent, outcome and cleanup](reports.md). The standalone command owns the proxy. Restore the original app URL, stop only your fixtures and keep reports outside temporary app state. [Automate this check](ci-resilience.md).

## Diagnose the result

- **No correlated requests.** Check the configured URL, single-header forwarding and observation window. Check pending and overflow counts. Missing observations alone leave the cause unknown.
- **Expected fault missing on an attributed call.** Check service, activation, method, relative path, rule precedence and probability. A complete contrary observation can fail the test.
- **Inconclusive recovery.** Check earlier injection, deactivation and the same dependency during verification. Read application assertions independently. Incomplete evidence cannot override a failed application assertion.

## Verify the example clients

From a source checkout with Go, Node.js, Python 3 and Make, run the following.

```sh
make smoke-cli
```

The check runs each fixture through the real CLI and inspects the reports for scoped fault injection and recovery. The propagation check sends overlapping requests with two distinct synthetic values, no value, and duplicate values. Its fixed-route fixture checks which headers arrived, then verifies that a later ordinary request carries no credential. These local tests exercise request-scoped handling in each example. The fixtures and dependencies belong on a trusted test network. They cannot establish that an application carries the capability on downstream calls outside the routes or code paths exercised by its tests.
