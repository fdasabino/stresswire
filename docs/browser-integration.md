# Browser authentication and embedded application

The management listener serves an engineering harness at `/app/`. It verifies browser authentication, API connectivity, scenario activation and live events against the same origin. Checkpoint C2 owns the production interface after design review. The proxy listener and file mode keep their existing responsibilities.

## Establish a session

1. Start managed mode with `make run-managed` and open `http://127.0.0.1:8082/app/`. The page itself is public on the numeric loopback listener. Catalog, mutations and streams require credentials.
2. As the local operator, issue a single-use bootstrap code from the private token file. This command displays the short-lived code in your terminal.

   ```sh
   printf 'Authorization: Bearer %s\n' "$(cat .stresswire/management.token)" |
     curl --noproxy '*' -fsS --header @- --request POST \
       http://127.0.0.1:8082/api/v1/browser/bootstrap
   ```

3. Paste the code into the harness and submit it. The browser sends the code once in a JSON body. On success it holds a session credential in tab memory and sends it explicitly in the Authorization header. The harness clears the input, uses no cookies or web storage, and does not put credentials in the address bar.
4. Use **List services**. To verify activation, enter the ID of an existing scenario and use **Activate scenario**. The harness reads the current ETag and sends it with the activation. It shows live request or change metadata as events arrive.
5. Use **End session** to revoke the active browser session. To revoke all browser sessions and pending codes, send the same authenticated CLI request from step 2 using `DELETE` and the path `/api/v1/browser/session`.

## Credential and policy contract

| Credential | Transport | Lifetime and invalidation |
| --- | --- | --- |
| Operator bearer | CLI request Authorization header, read from private token file | Existing operator lifecycle. Rotate the file with the managed process stopped. |
| Bootstrap code | Authenticated mint response, then the browser redemption body | Two minutes, one pending per process. Issuing another code replaces it. Redemption is atomic and single-use. |
| Browser session | Browser tab memory, sent as `Authorization: StresswireSession <credential>` | 30 minutes from issuance. Explicit logout, operator-wide revocation and restart invalidate it. Up to eight active sessions. Reloading or closing a tab loses the credential. |

Use `Sec-Fetch-Site: same-origin` from the browser and set `X-Stresswire-Browser: 1` on API requests. A mutation requires exact Origin, including its non-default management port. On reads, an absent Origin is accepted and a supplied Origin must match. Use fetch with `mode: "same-origin"`, `credentials: "omit"` and `redirect: "error"`. Legacy CLI callers send their bearer without browser headers. Issuing codes and operator-wide revocation are CLI privileges.

The server checks numeric loopback binding, the actual loopback peer and exact Host. It returns no CORS allow headers. It uses no ambient browser credentials. The origin, Fetch Metadata and custom header checks gate all browser writes including redemption and revocation. A 503 `session_capacity` leaves a valid unredeemed code available until expiry. The server stores hashes in process memory and checks expiry when it authenticates a request. Revocation interrupts live streams. A write authorised before expiry or revocation may finish. See the [security model](../SECURITY.md#management-listener).

## Assets and future Vite workflow

The Go executable embeds the small harness with no Node or build dependency. Application navigation uses the shell under `/app/`, while assets are served from `/app/assets/`. The server uses no-store caching, a restrictive CSP, same-origin resource policy and no-referrer headers. Missing assets return 404. The management API retains its own route tree and JSON errors.

C2 can replace the embedded harness with Vite output using `base: "/app/"`. The app shell will stay uncached. Only manifest-backed content-hashed assets will receive immutable caching. Use a Vite build watch and rebuild the Go binary to keep development on the management origin. HMR proxying and a production React pipeline are outside C1. Browser management requires a browser that supplies Fetch Metadata on numeric loopback HTTP. See the [architectural decision](adr/0004-browser-sessions-and-streaming.md).
