# Browser authentication and embedded application

The management listener serves the local Stresswire console at `/app/`. Its application, API and live events share the same numeric loopback origin.

## Establish a session

1. Start managed mode with `make run-managed` and open `http://127.0.0.1:8082/app/`. The page itself is public on the numeric loopback listener. Catalog, mutations and streams require credentials.
2. As the local operator, issue a single-use bootstrap code from the private token file. This command displays the short-lived code in your terminal.

   ```sh
   printf 'Authorization: Bearer %s\n' "$(cat .stresswire/management.token)" |
     curl --noproxy '*' -fsS --header @- --request POST \
       http://127.0.0.1:8082/api/v1/browser/bootstrap
   ```

3. Paste the code into **Bootstrap code** and select **Start session**. The browser sends the code once in a JSON body. On success it holds a session credential in tab memory and sends it explicitly in the Authorization header. The console clears the input. Credentials remain in the tab’s memory until expiry, logout or loss of the tab.
4. Open **Services** to inspect the configured catalog. Open **Scenarios** and select **Activate** on a saved scenario. Browse **Live traffic** while making requests through the proxy. The selected request’s inspector shows its captured revision, redacted path and separate fault and upstream-error indicators.
5. Use **End session** to revoke the active browser session. To revoke all browser sessions and pending codes, send the same authenticated CLI request from step 2 using `DELETE` and the path `/api/v1/browser/session`.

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
