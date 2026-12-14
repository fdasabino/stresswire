# Browser authentication and embedded application

The management listener serves the local Stresswire console at `/app/`. Its application, API and live events share the same numeric loopback origin.

## Establish a session

For a fresh catalog, run these commands from the checkout root with ports 8080 and 8082 free. Use a new private state directory. To work with the preconfigured example instead, use `make run-managed`.

```sh
make build
mkdir -m 700 .stresswire
./bin/stresswire start --db .stresswire/stresswire.db
```

In a second private terminal from the same directory, run the following command. Adjust the management address and token file for a custom instance. Add `--no-open` if you already have the page open.

```sh
./bin/stresswire ui --management 127.0.0.1:8082 --token-file .stresswire/management.token
```

Enter only the one-time code in **Bootstrap code** and select **Start session**. The browser clears the input, redeems the code and holds the session in tab memory. Run `stresswire ui` again after expiry, reload or restart. **End session** revokes this tab’s session. The management connection and event stream are independent of proxy forwarding. Losing the stream leaves you with historical observations.

### Manual alternative

Open `http://127.0.0.1:8082/app/`. The page is public on this local listener. The API and stream require credentials. In a private POSIX terminal, use the code from the response to this command.

```sh
printf 'Authorization: Bearer %s\n' "$(cat .stresswire/management.token)" |
  curl -q --noproxy '*' -fsS --header @- --request POST \
    http://127.0.0.1:8082/api/v1/browser/bootstrap
```

To revoke all sessions and pending codes, use the same authenticated request with `DELETE` and the path `/api/v1/browser/session`.

## Observe the first forward

1. On an empty Overview, choose **Bank example**. For this disposable upstream, run the following in a separate POSIX terminal with Node.js and port 8092 free.

   ```sh
   node -e 'require("node:http").createServer((req,res)=>res.end("ok")).listen(8092,"127.0.0.1")'
   ```

2. Choose **Add first service**. Enter service ID `bank`, upstream `http://127.0.0.1:8092`, route `/bank` and timeout `3s`. Select **Create service**. The details page shows the proxy base URL. Use that URL in your client and keep the path after the upstream base.
3. Expand **Try a local GET with curl**. Only run this example for a synthetic upstream where a GET on the base path is safe. With default listeners the command is

   ```sh
   curl -q --noproxy '*' -sS -o /dev/null -w 'HTTP %{http_code}\n' 'http://127.0.0.1:8080/bank'
   ```

4. Expect `HTTP 200` and **Forwarded**. Open the request to inspect dispatch and timings. **HTTP error injected** means Stresswire applied a fault. **Upstream error** identifies an upstream failure. End the fixture with Ctrl+C when finished.

Overview uses retained, fault-free forwarded 2xx responses for the current routes. An edit, a process restart or eviction can leave a service without matching evidence. The console sends no probes. A past response cannot establish present health. Process totals refresh every five seconds and can temporarily differ from the last minute of streamed completions.

For a resilience experiment, stop the example first. Follow the [banking tutorial](first-resilience-test.md) to start the application and its dependency. Supply the [application target file](resilience-testing.md) with `--targets targets.yaml` at startup. Restart with the same database and startup settings to apply a changed allowlist.

## Credential and policy contract

| Credential | Transport | Lifetime and invalidation |
| --- | --- | --- |
| Operator bearer | CLI request Authorization header, read from private token file | Existing operator lifecycle. Rotate the file with the managed process stopped. |
| Bootstrap code | Authenticated mint response, then the browser redemption body | Two minutes, one pending per process. Issuing another code replaces it. Redemption is atomic and single-use. |
| Browser session | Browser tab memory, sent as `Authorization: StresswireSession <credential>` | 30 minutes from issuance. Explicit logout, operator-wide revocation and restart invalidate it. Up to eight active sessions. Reloading or closing a tab loses the credential. |

Use `Sec-Fetch-Site: same-origin` from the browser and set `X-Stresswire-Browser: 1` on API requests. A mutation requires exact Origin, including its non-default management port. On reads, an absent Origin is accepted and a supplied Origin must match. Use fetch with `mode: "same-origin"`, `credentials: "omit"` and `redirect: "error"`. Legacy CLI callers send their bearer without browser headers. Issuing codes and operator-wide revocation are CLI privileges.

The server checks numeric loopback binding, the actual loopback peer and exact Host. It returns no CORS allow headers. It uses no ambient browser credentials. The origin, Fetch Metadata and custom header checks gate all browser writes including redemption and revocation. A 503 `session_capacity` leaves a valid unredeemed code available until expiry. The server stores hashes in process memory and checks expiry when it authenticates a request. Revocation interrupts live streams. A write authorised before expiry or revocation may finish. See the [security model](../SECURITY.md#management-listener).

## Development and distribution

Run the following from the repository root with Node 22.18 or later. CI uses Node 26.15.0.

```sh
(cd web && npm ci --ignore-scripts --no-audit --no-fund)
make web-build
make run-managed
```

Rebuild after editing the frontend, then restart Stresswire so Go embeds the new files. A clean fetch of the repository already contains the production assets for Go-only builds. Under `/app/`, the shell is served with `Cache-Control: no-store`. Vite manifest-backed JavaScript, CSS and font files have hashed names and immutable caching. Third-party notices are available at `/app/licenses.md`. The console uses the existing real browser policy during development, including a code issued by the operator. [ADR 0005](adr/0005-embedded-console.md)

When you run `make web-verify`, it regenerates TypeScript types from the OpenAPI contract and rebuilds the assets in temporary directories, then compares them to the checked-in copies. [Verification guide](verification.md)
