# Require a verified resilience test in CI

Use the [packaged GitHub Actions workflow](../.github/workflows/packaged-resilience.yml) to run the published **v0.3.0** Linux amd64 executable. It runs on pushes that change that workflow. Once the file is on the default branch, choose **Actions → Packaged resilience example → Run workflow** and select `outage` for the passing case. The other choices deliberately fail the job.

The [source-build workflow](../.github/workflows/resilience-example.yml) separately checks the repository's current executable against the checkout application. It retains its existing legacy suite and optional `deliberate_failure` banking test.

## Reproduce the packaged job locally

[Install v0.3.0](install.md) and use the matching checkout as in the [first test](first-resilience-test.md). From the repository root in a POSIX shell with Go 1.27.5, run these commands with `STRESSWIRE_BINARY` set to the absolute verified executable path.

```sh
reports=$(mktemp -d)
sh examples/ci/run.sh recipes "$reports" --case outage
```

Read `$?` immediately. The Linux runner also uses curl, tar, sha256sum and jq for package and report checks. Inspect `$reports/recipes.json` and `$reports/recipes.xml`. For a failing rehearsal use `sh examples/ci/run.sh controls "$reports/wrong" --case wrong-status`. For an inconclusive one use `sh examples/ci/run.sh controls "$reports/missing" --case missing-context`. The control reports are named `controls.json` and `controls.xml`.

## How the job protects the gate

1. **Verify the package.** The workflow pins actions, example source revision, version and archive SHA-256. It checks the download before extraction and verifies platform, revision and version before starting the fixture. Update these pins together on upgrade. Go builds only the sample application and bank.
2. **Isolate the run.** The [fixture driver](../examples/ci/run.sh) waits for both ephemeral loopback listeners and writes temporary routing and allowlist files. Use an isolated runner and a free proxy port per job (default 13880, override with `STRESSWIRE_CI_PROXY_PORT`). Standalone `test` needs no management credential.
3. **Capture status immediately.** The driver waits for the CLI and cleans up its own child processes and temporary files on normal exit or handled interruption. The workflow saves the status before uploading artifacts. A hard runner cancellation can prevent cleanup or upload. Use disposable runners and bounded job timeouts.
4. **Preserve evidence.** Only upload the selected JSON and JUnit files from a new directory, including on assertion failure. Keep access restricted. The example uses seven-day retention. Authored definitions can contain sensitive data. Exclude credentials, SQLite files, environment dumps and raw logs.
5. **Gate dependent jobs.** Require the original zero exit, both files, a successful upload, the selected case with verified intent and passed state, a passing run and released cleanup. Missing status fails closed. Use `needs: resilience` with the default success condition for dependent jobs. Never use `continue-on-error` for this gate.

| Exit | Meaning | CI action |
| --- | --- | --- |
| 0 | All required assertions passed and cleanup was confirmed | Check the selected case's intent and evidence policy before proceeding. |
| 1 | Assertion failure | Block. Inspect the application contract (`wrong-status`) or fault selection (`absent-fault`). |
| 2 | Invalid input, invocation or selection | Block. Check config, target and case ID. |
| 3 | Inconclusive evidence | Block. Diagnose [attribution](integration-recipes.md#diagnose-the-result) with `missing-context`. |
| 4 | Execution, infrastructure or output error | Block. Check fixture readiness, port ownership and fresh file paths. |
| 5 | Cleanup unconfirmed | Block. Inspect remaining state before retrying. |
| 124 / 130 | Deadline / cancellation | Block. Inspect any retained evidence and the job timeout. |

Pre-run errors can leave no report. A failed fault assertion can coexist with an inconclusive recovery. JUnit error totals alone cannot classify a run. A successful `report` command only confirms export. [CLI contract](cli.md#exit-status) · [Report semantics](reports.md)

## Adopt this in your repository

Check out your project's reviewed revision in place of the pinned sample. Keep the verified package in a private runner directory. Replace the sample's Go setup and driver with your app's build, bounded readiness check and [standalone test](integration-recipes.md#run-locally). Register cleanup before startup, track only owned child PIDs and wait for them during teardown. Capture the test exit even with shell fail-fast enabled.

Change the expected suite and case IDs, artifact paths and JSON checks together. Start with one deterministic case. Require the selected case explicitly in a mixed suite. Rehearse a failing and an inconclusive run separately before making this a required check. The same sequence applies to other CI systems.
