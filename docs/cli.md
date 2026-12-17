# Stresswire CLI

**Published v0.3.0** supports the commands below except `demo`. [Install a native archive](install.md) or build the unreleased D1 executable from a checkout with the Go toolchain declared in `go.mod`.

```sh
go mod verify
go build -trimpath -o bin/stresswire ./cmd/stresswire
```

On Windows choose `bin/stresswire.exe` and invoke it with the path syntax of your shell. Node is only required to rebuild the browser bundle or to run the TypeScript fixture. A versioned source build needs the corresponding checked-out commit and the dependencies in `go.sum`. No release download is required.

To install into the Go bin directory from the current checkout, run `go install -trimpath ./cmd/stresswire`. The output directory is `GOBIN` when configured, otherwise the bin directory under `GOPATH`.

Run `stresswire help` or `stresswire help <command>` for available flags. Use flags after the command. Output contains no terminal colour. Commands require no prompts. Machine output goes to stdout and errors, test summaries, and server logs go to stderr.

| Command | Flags and behavior |
| --- | --- |
| `demo` (unreleased) | Run the embedded banking example. Optional flags include `--case outage` (default) or `--case missing-context`, `--console`, `--json PATH` and `--junit PATH`. |
| `init` | `--dir DIR` defaults to the current directory. Creates `stresswire.yaml`, `targets.yaml`, and `suite.yaml` for the banking fixture. Existing files are protected. |
| `start` | `--config FILE` selects file mode. `--db FILE` enables managed mode and makes `--config FILE` an optional initial catalog. Managed options include `--management-listen HOST:PORT` (defaults to `127.0.0.1:8082`), `--token-file FILE`, `--targets FILE` (also `--test-targets`), and `--managed-request-logs`. Pre-create a private database directory. |
| `status` | `--management HOST:PORT --token-file FILE` selects one existing managed instance. `--json` returns the management status envelope. |
| `ui` | Uses the same connection flags. Opens the credential-free console URL and prints a short-lived single-use code for manual entry. Use `--no-open` to print the URL and code without launching an application. Use a private terminal. |
| `validate` | Accepts any of `--config FILE`, `--targets FILE`, and `--suite-file FILE`. Supplying all three also validates catalog references. `--managed` permits an empty initial managed catalog. |
| `test` | Standalone mode requires `--config FILE --targets FILE --suite-file FILE`. Managed mode requires `--management HOST:PORT --token-file FILE --suite ID`. Both accept `--case ID`, `--timeout DURATION` (default 2m, maximum 10m), `--json PATH` (default stdout), and `--junit PATH`. Use `-` for stdout with either format and `--json=` to disable the default JSON output. |
| `report` | `--management HOST:PORT --token-file FILE --run ID` retrieves a terminal retained report. `--format json\|junit` defaults to JSON. `--output PATH` defaults to stdout. Query history through the console or the management API to find a retained ID. |
| `version` | `--json` returns the available Go toolchain, platform, module version and VCS metadata. Version fields can be absent in an unversioned build. |

Legacy leading server flags still start the proxy, so `stresswire -config FILE` and `stresswire -db FILE` remain valid. Error statuses now follow the CLI contract below. The operator token defaults to `management.token` beside the database when starting managed mode. Connecting commands require the file path explicitly. They connect directly over numeric loopback, with no redirects or environment proxy. Keep the token file private.

## Local demo

**Unreleased D1.** The published v0.3.0 archive supports the [standalone banking test](first-resilience-test.md). For these commands, change to the directory containing your D1 binary (for example `cd bin`). Use `.\stresswire.exe` in PowerShell.

```sh
./stresswire demo
./stresswire demo --json outage.json --junit outage.xml
./stresswire demo --case missing-context
./stresswire demo --console
```

Each invocation runs one fresh experiment in a private temporary directory. The outage case checks a healthy bank read, one injected HTTP 503, fallback and verified recovery. Exit 0 requires passing assertions and confirmed run cleanup. The `missing-context` case deliberately omits the test context during the outage. Exit 3 means the application responded but the fault and recovery could not be established. Choose fresh export paths or use `-` for one stdout format. No reports are written by default.

Only `--console` opens a management listener. Enter the single-use code in **Bootstrap code**, choose **Start session**, then open **Resilience** → **Run history** and the printed run ID. Inspect the assertions and download reports before stopping the demo. When stderr is redirected, or if the code expires, use the displayed `ui --no-open` command in a private terminal with the path to your binary. The browser never opens automatically. This session has normal management privileges.

Execution has a 30-second budget plus bounded cleanup. Console mode retains the new run until Ctrl+C (exit 130) or ten minutes from launch (run exit status). Signing out ends the browser session only. A forced kill can leave private temporary files. Use a private local temporary directory, including restrictive NTFS permissions on Windows.

For your own application, copy the [verified recipe](../examples/resilience/recipes/recipes.yaml) into a separate project. The `init` retry example uses legacy intent. Follow the [context propagation examples](integration-recipes.md), adapt the assertions and validate before running a test. Keep test data isolated.

## Run tests

First try the [banking tutorial](first-resilience-test.md). In standalone mode the executable starts its own loopback proxy on the declared address. Before it begins a run it loads the fixed application allowlist, validates the configuration, initializes a private temporary SQLite database, and checks proxy readiness. The application and dependency are started separately and can run in another terminal or a CI fixture. The app must point at this proxy instance. State is removed after teardown, so write reports to explicit destinations when they need to outlive the invocation.

Managed mode runs a previously saved suite using its current revision. Add suites in the console or through the managed import API. The command will not import suite files or write catalog state in this mode. If an admission request’s result is uncertain, consult retained history before retrying. An interrupted or timed-out CLI attempts bounded cancellation of an acknowledged run. On a lost connection or process change, it may be unable to confirm cleanup. Inspect the managed instance before re-running.

These commands use a source-built binary and the database from the [legacy banking walkthrough](../examples/resilience/README.md). Import that suite before running the commands.

```sh
./bin/stresswire status --management 127.0.0.1:8082 --token-file .stresswire/resilience/management.token
./bin/stresswire ui --no-open --management 127.0.0.1:8082 --token-file .stresswire/resilience/management.token
./bin/stresswire test --management 127.0.0.1:8082 --token-file .stresswire/resilience/management.token \
  --suite account-resilience --case fallback-and-recovery --json managed-run.json --junit managed-run.xml
```

Replace `1` with the run ID returned by `test` before using `report`.

```sh
./bin/stresswire report --management 127.0.0.1:8082 --token-file .stresswire/resilience/management.token \
  --run 1 --format junit --output retained-run.xml
```

Reports use create-only files. The `test` command reserves file destinations before it sends application traffic and removes unused reservations on normal exit. Choose new paths for repeat runs. [Report formats](reports.md), [configuration reference](configuration.md)

## Exit status

| Code | Meaning |
| ---: | --- |
| 0 | Command completed. For `test`, all required assertions passed and cleanup was confirmed. |
| 1 | At least one required assertion failed. |
| 2 | Invalid invocation, configuration or test selection. |
| 3 | Test evidence was inconclusive. |
| 4 | Infrastructure, execution or report-output error. |
| 5 | Run or process cleanup could not be confirmed. |
| 124 | Execution or the CLI deadline expired. |
| 130 | Execution was cancelled or the CLI was interrupted. |

A managed or standalone run that was cancelled because the CLI deadline expired can have a durable state of `cancelled` and a CLI exit of 124. CLI cleanup and output errors can supersede an engine result. `report` returns 0 when it exports a report successfully, including a report for an unsuccessful test. CI should gate on the exit status from `test`.

The runner independently limits each run to two minutes and applies each configured case and request timeout. A longer CLI deadline allows time for startup and report retrieval.

## Troubleshooting

- **Database could not open.** Use a private, writable state directory. A live instance can hold the SQLite lock. If the file is corrupt, keep the database and sidecars for inspection or restore a consistent backup.
- **Port already in use.** Pick a free numeric loopback port in `server.listen` and point the application’s dependency URL at that port. Stop any previous instance using the management port or choose a separate management port at startup.
- **No application target or missing scenario.** Verify the three input files together. Managed targets come from the allowlist loaded at startup, and managed suites use scenarios in the instance catalog.
- **Inconclusive observations.** Confirm the application forwards `X-Stresswire-Test-Context` on relevant calls to its fixed Stresswire routes. Unattributed calls cannot establish dependency evidence. [Integration recipes](integration-recipes.md)
- **Authentication or browser rejection.** Use the exact numeric loopback authority and the selected instance’s private token file. Enter the one-time code in the console. Browser support and expiry are described separately. [Browser integration](browser-integration.md)
- **Report unavailable or output already exists.** Wait for terminal state, check the retained run ID, or select a new destination. Managed storage retains the most recent 64 runs.
- **Cancellation or cleanup unconfirmed.** The CLI bounds its wait for confirmation. Inspect persisted managed state or the local process before retrying. An interrupted standalone process that could not unwind normally may leave its private temporary directory.
