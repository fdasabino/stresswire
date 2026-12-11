# Run your first resilience test

The fixture models an account application that reads a balance from a banking provider. Stresswire routes the dependency call through a loopback proxy. The runner sends test requests to the account application. The application propagates the step capability on the relevant dependency calls, allowing the runner to inject its private fault and attribute evidence. No external service or credential is needed.

From the repository root, build Stresswire.

```sh
make build
```

In a terminal, start the application and its synthetic dependency.

```sh
go run ./examples/resilience
```

Wait for the `application=… dependency=…` readiness line, then run one saved case from another terminal.

```sh
./bin/stresswire test --config examples/resilience/bootstrap.yaml \
  --targets examples/resilience/targets.yaml --suite-file examples/resilience/suite.yaml \
  --case fallback-and-recovery --json banking-run.json --junit banking-run.xml
```

Expect exit 0. The dependency normally returns a live balance. During the injected outage, the application retries within a bounded deadline and returns its fallback. After restoration, the test expects a live application response and evidence that the dependency responded.

Run the same command with `--case deliberately-wrong-contract` and two new output paths. The injected-fault and recovery assertions pass, but the application status assertion fails because the app returns HTTP 200 instead of 503. Expect exit 1. This distinguishes a successful injection from a successful resilience test.

Stop the fixture with Ctrl+C. The `test` command already stopped its proxy and removed its temporary state. Use [the CLI reference](cli.md) for managed execution, or [the CI guide](ci-resilience.md) for a single shell command that starts and cleans up the fixture.
