# Run resilience tests in CI

Use the repository’s [resilience example workflow](../.github/workflows/resilience-example.yml) as the starting point. It checks out the explicitly selected commit SHA, uses the toolchain pinned in `go.mod`, and verifies Go modules before building a CGO-free binary. Workflow actions are pinned to commit SHAs. The separate [repository verification workflow](../.github/workflows/ci.yml) retains its existing checks.

The fixture driver starts the synthetic checkout application and its payment provider and waits for both loopback listeners. It writes temporary YAML identifying their assigned ports, then runs the standalone CLI. The driver stops the fixture processes and removes its temporary state when it exits. No operator credentials or external service accounts are needed.

Run the same sequence locally.

```sh
CGO_ENABLED=0 make build
sh examples/ci/run.sh ecommerce resilience-reports
```

Choose a new report directory for another run. Set `STRESSWIRE_CI_PROXY_PORT` when the example proxy port, 13880, is occupied. The runner needs its own free loopback port per job. Use an isolated runner or job environment when other users or untrusted processes share the host.

To test the other projects, substitute `banking`, `fintech`, or `ai-fallback`. Append `--case fallback-and-recovery` to select the passing banking case. To exercise the failure gate on GitHub, dispatch the example workflow with `deliberate_failure=true`. It runs the banking case `deliberately-wrong-contract`, uploads `banking-resilience-reports`, and exits 1 after the upload.

The example workflow captures the CLI exit code, uploads only the JSON and JUnit paths even on assertion failure, and finally exits with the captured code. Any deployment job in your own workflow can depend on that gate. An inconclusive run returns nonzero. A startup failure can produce no report, so the upload step warns when the files are absent and the gate still fails. The separate release platform workflow covers native Go and CLI verification. [Platform verification](platform-compatibility.md), [GitHub Actions artifacts](https://docs.github.com/en/actions/tutorials/store-and-share-data)

Keep authored test definitions and artifacts free of credentials. Artifact retention is set to seven days in the example. Do not upload databases, token files, environment dumps, or raw traffic logs. [Threat model](../SECURITY.md), [exit codes](cli.md#exit-status), [report semantics](reports.md)
