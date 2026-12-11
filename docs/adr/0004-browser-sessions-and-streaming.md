# ADR 0004 · Same-origin browser sessions and bounded event streaming

Status: Accepted for Checkpoint C1

## Delivery and development

Serve the application under `/app/` on the existing numeric loopback management listener. Keep `/api/v1/` reserved for the management API. The embedded C1 harness is a small HTML document and an external JavaScript module. Return the HTML for application navigation and 404 for missing assets. Serve unversioned assets and HTML with `Cache-Control: no-store`. Keep the proxy listener and file-mode operation independent of browser code.

In C2, build the React application with Vite's `/app/` base and embed the build output in the Go binary. Serve only emitted static files, give content-hashed assets a long immutable cache lifetime, and keep the app shell uncached. Use a Vite build watch and rebuild the Go binary to exercise the same origin in development. C1 does not proxy a Vite dev server or add cross-origin access. Go serves the same payload and enforces the same policy for development and release. [Vite production build](https://vite.dev/guide/build), [Vite manifest](https://vite.dev/guide/backend-integration.html)

Restrict the app with a CSP allowing same-origin scripts and connections and denying frames, inline scripts, form submission and extension of the document base URL. Apply same-origin resource policy, no referrers, no MIME sniffing and no CORS allow headers. Require the exact management Host and a real loopback peer on every request. Browser application assets admit same-origin navigation and direct visits. Browser API calls require `Sec-Fetch-Site: same-origin`. If Origin is sent it must equal the exact `http://` origin, including the port. Browser writes and bootstrap redemption additionally require that Origin and a custom request header. Continue rejecting Origin and Fetch Metadata headers on the CLI bearer path. [Fetch Metadata](https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Fetch_metadata)

## Browser credentials

The CLI bearer token remains an operator credential. An authenticated CLI request can mint one pending random 256-bit bootstrap code per process. A new code invalidates any pending code and expires after two minutes. Paste the code into the same-origin application and redeem it in a JSON POST body. The exchange consumes the code atomically. No bootstrap material is accepted in a URL.

The exchange returns a random 256-bit browser credential with a fixed 30-minute expiry and a distinct Authorization scheme. Store it only in tab memory and cap the server at eight active sessions. Store hashes with expiry and revocation signals in process memory. Browser sessions can use normal operator API operations and the event stream. Only a CLI bearer can mint a bootstrap, or revoke every browser session and pending code. A tab can revoke its own session. Closing or reloading a tab discards its credential, and process restart invalidates all browser credentials. In-flight requests already authorised can finish. Active streams finish promptly on expiry or revocation.

Use explicit Authorization on browser fetches instead of cookies. Cookies are scoped to a host and path across ports, and implementations differ on Secure cookies on local HTTP. The chosen design avoids ambient authentication and uses an explicit same-origin custom header, Origin and Fetch Metadata checks for browser mutations. Browser clients read SSE from a fetch response so Authorization stays in a header. An operator must trust the local machine, browser extensions and code served on this origin. Loopback HTTP does not provide TLS confidentiality or peer identity against a privileged local actor. [CSRF protections](https://developer.mozilla.org/en-US/docs/Web/Security/Attacks/CSRF), [SSE wire format](https://html.spec.whatwg.org/multipage/server-sent-events.html)

## Live transport and data ownership

Use one process identifier shared by status and streams. A cursor combines that identifier with the ring sequence. Send a reset for a changed process or a cursor ahead of the current window. Report an explicit gap before replaying retained entries when the requested sequence has been overwritten. Start at the current tail without a resume cursor. Replay in batches of no more than 100 and read the checkpoint B ring directly. Retain the existing polling API and the independent traffic counters.

Admit up to four concurrent streams, separately from short management calls. Use one handler per stream with bounded pages, a periodic read while idle or replaying, heartbeats, and a per-write deadline. Perform no network work under the ring mutex. Avoid publisher-side notification or subscriber queues so the proxy write path stays unchanged. Cancel on disconnect or managed shutdown and release the stream slot.

The OpenAPI document remains the source for JSON shapes. The streaming specification adds cursor and framing rules. Evaluate the OpenAPI 3.1 generator `openapi-typescript` for the C2 build with a pinned version, lockfile, and a generated-diff check. Defer that dependency until there is a TypeScript consumer. [OpenAPI TypeScript](https://openapi-ts.dev/introduction)
