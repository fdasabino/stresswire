# Run your first Stresswire test

This walkthrough uses the **published v0.4.0 executable** and a synthetic app. [The embedded demo](cli.md#local-demo) runs the same outage without the fixture. Already have a test app? [Connect one dependency](integration-recipes.md).

## Run the verified outage

[Install the executable](install.md) and keep `STRESSWIRE_BINARY` set in that shell. Obtain the [matching example source](https://github.com/fdasabino/stresswire/tree/v0.4.0) with `git clone --branch v0.4.0 --depth 1 https://github.com/fdasabino/stresswire.git` or use an existing matching checkout. Run the following from the repository root. Go 1.27.5 builds the sample application and bank. The first build can download modules.

### macOS or Linux

```sh
reports=$(mktemp -d)
sh examples/ci/run.sh recipes "$reports" --case outage
```

Check `$?` immediately. The [helper](../examples/ci/run.sh) starts both fixtures, sets their loopback addresses in temporary YAML and invokes the packaged runner. It stops them on exit. If proxy port 13880 is busy, set `STRESSWIRE_CI_PROXY_PORT` to another free port. Inspect `$reports/recipes.json` and `$reports/recipes.xml`. Use a fresh directory on each run.

### Windows PowerShell or manual setup

Use two terminals in the checkout root. Start the app and bank in the first terminal with `go run ./examples/resilience`. Wait for `application=127.0.0.1:8091 dependency=127.0.0.1:8092`. Leave port 8080 free for the runner. In the installation shell run the following.

```powershell
$reports = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))
& $env:STRESSWIRE_BINARY test --config examples/resilience/recipes/stresswire.yaml --targets examples/resilience/targets.yaml --suite-file examples/resilience/recipes/recipes.yaml --case outage --json "$reports/recipes.json" --junit "$reports/recipes.xml"
$LASTEXITCODE
```

On POSIX use the same test arguments after `"$STRESSWIRE_BINARY" test` with a fresh `reports=$(mktemp -d)`. Stop the fixture with Ctrl+C after testing.

## Read the result

Exit 0 and `cleanup: released` mean the run passed and relinquished its private activation. Inspect the selected case in [both reports](reports.md). Expect JSON `intent: verified` and `state: passed`, with matching JUnit properties `case.outage.intent` and `case.outage.outcome`.

| Phase | Application at /snapshot | Attributed bank evidence |
| --- | --- | --- |
| Baseline | Live balance 42 | Bank responds |
| Outage | HTTP 200, cached 40 | Exactly one injected HTTP 503 |
| Recovery | Live balance 42 | Same bank responds after the fault is removed |

The [recovery assertion](resilience-testing.md#what-recovered-proves) checks communication and the allowed application status. Separate assertions check live mode and balance 42. A forwarded bank 404 could satisfy the communication check while the app still serves cached data.

**Try a negative control.** In the POSIX helper, use `sh examples/ci/run.sh controls "$reports/missing" --case missing-context`. In the manual command, use `examples/resilience/recipes/controls.yaml`, select `--case missing-context` and choose new output paths. Exit 3 is intentional. The app returned HTTP 200 without forwarding the context during the fault step. The runner cannot establish that the bank fault happened or that the app recovered from it. Compare [wrong-status and absent-fault](../examples/resilience/recipes/README.md#negative-controls), which exit 1.

## Inspect a fresh run in the console

Standalone runs end with their temporary proxy. Their exported files survive. For a saved run, start the manual fixture above and follow [guided banking authoring](browser-integration.md#author-a-test-in-the-console) using a fresh private database. Set the executable path in each shell. Leave 8082 free for management. Use the existing inactive `unavailable` scenario, review the verified case, then run it. From **Run history**, inspect the recorded steps and download JSON and JUnit before ending the session. Stop both processes with Ctrl+C. Managed state and the operator token remain private to that project.

## Start a project

For your own application, [adapt the three inputs](integration-recipes.md) and [automate the gate](ci-resilience.md). To explore the older retry example, run the following from a POSIX shell in a fresh project location.

```sh
"$STRESSWIRE_BINARY" init --dir .stresswire/retry
"$STRESSWIRE_BINARY" validate --config .stresswire/retry/stresswire.yaml \
  --targets .stresswire/retry/targets.yaml --suite-file .stresswire/retry/suite.yaml
```

The generated `fallback-and-recovery` case uses the [retrying /balance application](../examples/resilience/README.md) with legacy intent. Validation checks the files offline. The [verified recipe](../examples/resilience/recipes/recipes.yaml) is the starting point for explicit dependency proof.
