# ADR 0007 · CLI and isolated headless execution

Use one standard-library FlagSet per command with a single dispatch point. Eight commands and a flat flag model fit Go’s built-in parsing, usage and duration support. Cobra would add richer nested help, completions and command discovery for a larger hierarchy. We do not need those features for this surface. Keep leading server flags as the legacy spelling of `start`. [Go flag](https://pkg.go.dev/flag), [Cobra](https://github.com/spf13/cobra)

Standalone `test` binds the numeric loopback proxy address from YAML, creates a private temporary SQLite database, and constructs the existing control plane and runner in the current process. It waits for the listener to accept a connection before admitting a run. It does not create a management listener, operator credential, or subprocess. The caller starts the application and dependency separately. The application uses the configured proxy address for the duration of the test.

Managed `test` reads an existing suite and ETag, submits the revision-checked run request, observes the durable run, and attempts cancellation of the acknowledged run on interruption. It never imports or replaces an operator definition implicitly. It uses the bearer API over a direct connection to an explicitly selected numeric loopback endpoint. Admission has no automatic retry.

The durable engine outcome drives the command exit status. A CLI wait timeout or interruption triggers bounded cancellation and cleanup, then preserves the available durable report. The authoritative JSON format stays unchanged. JUnit projects assertions and run lifecycle into CI test cases. Required inconclusive assertions, run interruptions, and cleanup failures are represented as errors. Startup failures before admission have no durable run report.

Keep machine output on stdout and diagnostics on stderr. Report paths are explicit and use create-only private files. A temporary database can be deleted after teardown while requested reports remain in their caller-selected locations.
