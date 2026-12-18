# Browser authentication and embedded application

The management listener serves the local Stresswire console at `/app/`. Its application, API and live events share the same numeric loopback origin.

## Establish a session

For a temporary session on **v0.4.0**, see [demo console access](cli.md#local-demo). For a persistent v0.4.0 experiment, jump to [guided authoring](#author-a-test-in-the-console). To explore an empty catalog with [the published executable](install.md), use a fresh working directory and free ports 8080 and 8082. The following commands assume a POSIX shell. For a source build, set `export STRESSWIRE_BINARY="$PWD/bin/stresswire"` in the checkout root after `make build`.

```sh
mkdir -m 700 .stresswire &&
  "$STRESSWIRE_BINARY" start --db .stresswire/stresswire.db
```

In a second private terminal in that directory, set `STRESSWIRE_BINARY` to the same absolute path. Request a one-time code and open the printed URL manually. Adjust the management address and token path for a custom instance.

```sh
"$STRESSWIRE_BINARY" ui --no-open --management 127.0.0.1:8082 --token-file .stresswire/management.token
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

## Author a test in the console

Use the [installed v0.4.0 executable](install.md) and the [matching checkout](first-resilience-test.md#run-the-verified-outage). The commands here use a POSIX shell. For a source build, set `export STRESSWIRE_BINARY="$PWD/bin/stresswire"` in the checkout root. Stop other tutorial processes before reusing ports.

Start the [synthetic application](../examples/resilience/README.md) with `go run ./examples/resilience` unless it is already running. For the banking recipes, use a fresh managed database and the [recipe catalog](../examples/resilience/recipes/stresswire.yaml). In a second terminal from the checkout, run

```sh
state=$(mktemp -d)
printf '%s\n' "$state"
"$STRESSWIRE_BINARY" start --db "$state/catalog.db" --config examples/resilience/recipes/stresswire.yaml \
  --targets examples/resilience/targets.yaml
```

Copy the private directory path printed before the startup logs. In a third private terminal at the checkout root, set `state` and `STRESSWIRE_BINARY` to the same absolute paths. Wait for `management listening`, then run the following.

```sh
"$STRESSWIRE_BINARY" ui --no-open --management 127.0.0.1:8082 --token-file "$state/management.token"
```

Open the printed URL, enter the one-time code and select **Start session**. In PowerShell, use a fresh private NTFS directory, `& $env:STRESSWIRE_BINARY` and the same arguments on one line.

1. In **Scenarios**, review the saved rules or choose **New scenario**. The four starters set an HTTP 503, a 2s delay, an HTTP 429 with a seven-second Retry-After hint, or malformed JSON. They replace only the first rule’s fault parameters, retaining probability, matching and later rules. Response replacement and custom parameters remain in **Fault type**. For the outage example select `bank`, match `GET` and `/balance`, and use 100%. Save inactive. **Activate** on the scenario list affects live traffic immediately. A private run needs no live activation.
2. In **Resilience**, create or open a suite and choose **New test**. Choose **Fault and response checks** (**Verified resilience** in v0.4.0) to require an attributed fault and subsequent communication. **Application only** can run direct requests with no scenario. With a scenario it still checks application behaviour only.
3. Enter a test ID and select the target and scenario. **Configure requests** starts with blank expected statuses. With the example target `account-application` and an exact matching banking rule, **Use banking recipe** supplies the editable [E4 expectations](../examples/resilience/recipes/README.md). Matching IDs alone cannot establish what your application returns.
4. Review the baseline, private fault, application behaviour and recovery. The example calls the **application** at `/snapshot`. The app forwards the test context to the **dependency** at `/bank/balance`. A verified case needs an application assertion and **Expected fault injected** on the same active request, plus **Dependency communication** (**Dependency recovery** in v0.4.0) on the final request. A 429 can demonstrate handling of the hint. Request counts cannot demonstrate backoff or retry timing.
5. Switch between **Guided editor** and **Advanced editor** to edit the same draft. Use advanced controls for additional steps, ordering and recovery waits. Review the selected assertion before changing its type. **Review test** validates against the running process. Confirm the application expectations before saving. For stale edits, inspect the latest revision and explicitly reapply the draft before reviewing again.
6. **Review and run** checks the saved definition and explains the assertions and outcomes. Only **Run test** or **Run suite** sends application requests. Check all targets for side effects before starting. The runner captures its current configuration at admission. Avoid changing scenario rules during review.

Legacy cases retain their original semantics when edited. For an intentional conversion, export the suite, set the new intent and appropriate assertions explicitly in YAML, validate the file and review the replacement before confirming. Historical reports keep their original definitions. Use only synthetic, non-secret expectations. Drafts are held in memory while editing. Leaving the editor, reloading the tab or ending the session can discard unsaved changes.

## Reading a resilience run

Open **Run history** and choose a run. The outcome appears beside the recorded intent. A **Passed** case with **Fault and response checks** confirms the configured application assertions, the intended fault and subsequent communication with that dependency. A forwarded 404 can qualify. Check the [separate evidence for HTTP success and business behaviour](resilience-testing.md#what-recovered-proves). An application-only pass covers application assertions. Legacy cases keep their original rules, including reports recorded before intent existed. For **Mixed intents**, use **Recorded test case** to inspect each outcome independently.

Read the application response and dependency evidence together under **Execution steps**. Expand a request with Enter or Space for the individual expectations, recorded values and proxy samples. A selected delay can end in cancellation before forwarding. Sample counts can be smaller than the number of captured completions. Overflow and calls still pending at close are separate gaps. A Retry-After check cannot establish when a client retried.

For missing attribution, check the dependency route through Stresswire, test context forwarding and the observation window. The report cannot determine the cause from missing calls. A later successful response alone cannot establish recovery. A complete forward without the expected fault can fail the case even when the application responds as expected. Check **Cleanup** independently of that outcome.

**Run details** shows revisions and timestamps. **Download JSON** retrieves the [recorded report](reports.md) with its authored definition. **Download JUnit** exports the same terminal run for CI. Both require the current authenticated session. Protect the files. **End session** signs out this tab. Stop the server and fixture with Ctrl+C in their terminals. The managed database and operator token remain in the private directory.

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
