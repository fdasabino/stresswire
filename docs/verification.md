# Engineering verification

## Required checks

Run commands from the repository root with Go 1.27.5 or later, Make, and a C compiler for `-race`. The command lifecycle test, integration tests, smoke example and network benchmarks need loopback sockets. The managed smoke target also uses curl and free ports 8080–8082. The Go module cache must be populated before running offline. Vulnerability scanning uses the public Go vulnerability database.

| Command | Evidence |
| --- | --- |
| `make fmt-check` | Fails if a Go file needs formatting. |
| `make lint` | Formatting and `go vet` across the workspace. |
| `make test-unit` | Package tests and the normal seed corpus for fuzz targets. |
| `make test-integration` | Synthetic loopback proxy and managed lifecycle assertions, including both 10,000-request workloads. |
| `make test-race` | Unit and network tests with the race detector. |
| `make smoke-resilience` | End-to-end synthetic application, private fault activation, an attributable passing test and an intentionally failed application assertion. |
| `make web-verify` | Frontend tests, type checking, OpenAPI type generation and a clean comparison of the embedded build. Run `npm ci --ignore-scripts --no-audit --no-fund` from `web/` first. |
| `make fuzz` | Bounded independent fuzz runs for YAML, HTTP targets, management JSON, browser credentials, event cursors and YAML test definitions. Defaults to 5s per target with two workers. Override with `FUZZ_TIME=30s FUZZ_PARALLEL=2`. |
| `make workload` | Fresh file-mode and managed workload runs, including concurrent configuration commits and event overflow. Use `WORKLOAD_COUNT=3` for repeated samples. |
| `make benchmark` | Three samples for proxy forwarding, rules, event recording, snapshot publication and managed commits. Override `BENCH_COUNT` or `BENCH_TIME` for repeated comparisons. |
| `make vuln` | Pinned govulncheck source analysis. Uses `go run` without installing a binary on PATH. |
| `CGO_ENABLED=0 make smoke-managed` | Standalone-build local smoke test with authenticated CRUD, fault attribution and graceful and forced restart recovery. |
| `make verify` | Formatting, vet, tests, race detector, fuzz smoke tests, and an executable build. |

Run `make vuln` and `make benchmark` separately for checkpoint reviews. Keep their unfiltered output and record the Go version, OS, CPU, fixture, concurrency and operator-selected benchmark flags. Report blocked commands separately from failures and hosted CI runs. The management package tests compare the catalog API, browser exchanges, SSE data shapes and design fixtures to the OpenAPI contract. The CI workflow adds module integrity checks, a CGO-free managed smoke run, and the vulnerability scan.

To profile allocation sources without changing proxy buffers, write the test executable and profile to a temporary directory.

```sh
profile_dir=$(mktemp -d)
go test -run '^$' -bench '^BenchmarkProxyForwarding$' -benchtime=1s \
  -memprofile "$profile_dir/alloc.pprof" -o "$profile_dir/bench.test" ./tests/benchmarks
go tool pprof -top -alloc_space "$profile_dir/bench.test" "$profile_dir/alloc.pprof"
go tool pprof -alloc_space -list 'ReverseProxy.*copyResponse' \
  "$profile_dir/bench.test" "$profile_dir/alloc.pprof"
```

Run `make smoke-browser` for the targeted real-browser check. It uses Node with a built-in WebSocket client and headless Chrome. On macOS it defaults to the standard Google Chrome application path. Set `STRESSWIRE_CHROME` to an executable on other setups. The test uses disposable state and ephemeral loopback ports. It verifies embedded styles and self-hosted fonts, code redemption, service and scenario editing, revision conflict review, activation conflicts and deactivation, streamed request details, YAML validation and import, and logout. The Go asset tests independently verify CSP, route separation, origin checks and cache headers. See the [manual walkthrough](browser-integration.md).

For the first-service journey, run `make build`, install the pinned harness with `npm --prefix tests/browser/compat ci --ignore-scripts --no-audit --no-fund`, then run `node tests/browser/onboarding.mjs` with Chrome and curl installed. This uses fresh databases and synthetic loopback services at 1440 and 390 CSS pixels. It checks keyboard access, URL copying, duplicate routes, stale edits, fault versus upstream dispatch, recovery, expiry and disconnection. Set `STRESSWIRE_CAPTURE_DIR=dist/u1/review/after` to capture the states. For comparison set a separate output directory, point `STRESSWIRE_BINARY` at the v0.2.0 executable and append `--baseline` to replay the prior workflow without U1-specific assertions.


The network proxy benchmarks include authenticated SSE readers with one and four active connections. To isolate the synthetic-response path and SSE framing without socket binds, run:

```sh
go test ./internal/management -run '^$' -bench '^BenchmarkSyntheticProxyWithStreams$' -benchmem -count=3
```

This fixture uses in-memory HTTP pipes for SSE and a pre-upstream synthetic fault. Compare its subscriber variants only within the fixture.

## Go guidance and third-party review

No Go-specific installed Agent Skill was found in the inspected Codex and user skill directories. The installed Finton API and bug reproduction skills apply to that project’s entry points. Stresswire uses official Go guidance for [idiomatic Go and errors](https://go.dev/doc/effective_go), [context propagation](https://pkg.go.dev/context), [race detection](https://go.dev/doc/articles/race_detector), [defensive coding](https://go.dev/doc/security/best-practices), [testing and benchmarking](https://pkg.go.dev/testing), [fuzzing](https://go.dev/doc/security/fuzz/), and [structured logging](https://pkg.go.dev/log/slog).

The project skills use the [Agent Skills specification](https://agentskills.io/specification). Review the invoked third-party instructions and script paths for external data transfer, package installs, credentials, hooks, and Git mutations. The skill-creator validator only reads and parses frontmatter and scans for placeholders. Mainline’s installed skill suggests a shell-piped installer and supports hooks, note rewrites and publication. Checkpoint A preflight reported `NOT_IN_GIT_REPO`. Checkpoint B preflight found the Git baseline and reported `not_initialized`. Graphify’s bundled Codex skill can install packages, use semantic providers, and configure hooks or watchers. RTK can rewrite commands through hooks or run pipelines that invoke models. Use the local workflows described below.

## Tool inventory and installation

| Tool | Status at Checkpoint A setup | Use |
| --- | --- | --- |
| Go | Present, 1.27.5 on darwin/arm64 | Required compiler and verification tooling. |
| gopls | Missing from PATH | Optional editor diagnostics. |
| golangci-lint | Missing from PATH | Optional additional local linting. |
| govulncheck | Missing from PATH | `make vuln` uses the pinned Go module entry point. |
| Staticcheck | Missing from PATH | Optional standalone static analysis. |
| Delve (`dlv`) | Missing from PATH | Optional debugger. |
| Graphify (`graphify`) | Present, 0.9.64 | Optional local code graph. |
| Mainline (`mainline`) | Present, v0.5.1 | Read-only preflight requires a Git checkout. |
| RTK (`rtk`) | Present, 1.3.0 | Optional exploratory output filtering. |

Install only the missing tools you need. Go-installed binaries land in `go env GOBIN` or, by default, the `bin` directory under `go env GOPATH`.

```sh
go install golang.org/x/tools/gopls@v0.24.0
brew install golangci-lint
go install golang.org/x/vuln/cmd/govulncheck@v1.10.0
go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
go install github.com/go-delve/delve/cmd/dlv@v1.27.2
```

See the maintainers’ installation and compatibility notes for [gopls](https://go.dev/gopls/), [golangci-lint](https://golangci-lint.run/docs/welcome/install/local/), [govulncheck](https://go.dev/doc/security/vuln/), [Staticcheck](https://github.com/dominikh/go-tools/releases/tag/2026.2.2), and [Delve](https://github.com/go-delve/delve/releases/tag/v1.27.2).

### Optional developer workflows

- **Graphify** can map dependencies and call paths. The local AST-only extraction completed successfully in a temporary directory. From the repository root, use `graphify extract . --code-only --out "$(mktemp -d)"` and inspect results against source. Keep graph output local and out of Git. Avoid semantic extraction, global merge, and network integrations for this project. [Graphify documentation](https://github.com/Graphify-Labs/graphify)
- **Mainline** can check for overlapping work in a configured Git checkout. Start with `mainline preflight --json` and inspect only the reported overlap. This checkout has Git history and remains uninitialised for Mainline. Enable repository hooks or intents only as part of an authorised Mainline setup. [Mainline documentation](https://github.com/mainline-org/mainline)
- **RTK** can compact exploratory reads such as `rtk rg -n 'ReverseProxy' internal`. Run verification directly through Make and retain its output. Hook and pipeline installation is outside the verification workflow. [RTK documentation](https://github.com/rtk-ai/rtk)

#### Archify diagrams

The [project skill](../.agents/skills/archify/SKILL.md) documents how to use Archify for local interactive architecture and workflow diagrams. The optional installer uses Python 3 to download and verify the pinned Apache-2.0 release archive in `.archify/`. Archify requires Node.js 18 or later. Its own license and third-party notices are included in the archive. [Archify v3.3.5 release](https://github.com/tt-a1i/archify/releases/tag/v3.3.5)

```sh
archify_cli=$(python3 scripts/install-archify.py)
ARCHIFY_UPDATE_CHECK_DISABLED=1 node "$archify_cli" doctor
```

In PowerShell, set `$env:ARCHIFY_UPDATE_CHECK_DISABLED = '1'` and run `node (python scripts/install-archify.py) doctor`. A browser is needed for Archify's visual checks. The installer is only used on demand and the repository ignores the installed package and local diagram output.

## D2 resilience browser coverage

The [D2 design handoff](design-handoff/resilience-testing.md) documents the approved console extension. `make smoke-browser` runs the existing console workflows and the resilience console against the local synthetic fixture. `make smoke-resilience` exercises the runner and fixture independently of the console.

The browser smoke driver creates isolated temporary state, starts the management binary with a fixture startup allowlist and opens Chrome with a temporary profile. Set `STRESSWIRE_RESILIENCE_SCREENSHOTS` to an output directory to capture the test editor, failed and running details, and compact inconclusive evidence. The checks require permission to bind loopback sockets.

| Journey | Browser verification evidence |
| --- | --- |
| Suite and case authoring | Create an empty suite, add and edit a case, inspect all supported step and assertion field groups, and verify suite revisions. Use an operator write to force a stale editor response. Check that the draft stays visible and the UI requires explicit review before retrying. |
| Definition transfer | Validate invalid and valid YAML. Import a new suite and explicitly replace a reviewed revision. Download the saved YAML and compare the fixture identity and ordered cases. |
| Isolated execution | Start the passing fixture and verify committed progress and a passed recovery check. Start the deliberately failing fixture and verify a failed application assertion alongside the passed fault assertion. Inspect the live scenario before and after the executions. |
| Evidence and cancellation | Use a fixture without capability propagation to verify an inconclusive proxy assertion. Start a bounded wait, request cancellation, and wait for a persisted terminal state. An admission while the run is active should visibly explain the occupied slot. |
| Results and reports | Open a historical run after editing its saved suite. Verify the captured revision, case, evidence and assertion summary. Download the terminal JSON and parse its ID, state, recorded cases and cleanup. The browser journey for expiry of a retained report is pending. |
| Recovery of the interface | Disconnect the lifecycle stream and verify periodic reads of active runs. Reconnect and verify reconciliation from the persisted resource. Timed browser session expiry during an active run remains pending as an end-to-end journey. |
| Desktop and compact | Capture real browser screenshots at the review widths. Walk the skip link, tabs, editing controls, timeline, dialogs, cancellation and report download by keyboard. Verify labels, focus entry and return, status announcements and horizontal overflow. |

Keep credentials out of fixtures and browser logs. Compare only documented application and proxy fields. A fault badge, a returned HTTP status and the overall run result are three independent signals. Use `make web-verify` to run the frontend tests and compare regenerated API types and bundles with the checked-in assets. The browser smoke driver serves the console from the compiled Go executable.

## Checkpoint E CLI and recipes

- `go test ./cmd/stresswire -run TestCLI -count=1 -v` checks parsing, exit status, project scaffolding, report serialization, authenticated managed execution, and standalone execution, cancellation, timeout, state isolation and cleanup. The signal test uses a subprocess where the platform supports delivering an interrupt through Go.
- `CGO_ENABLED=0 make smoke-cli` uses the real executable with the banking, checkout, account balance and provider fallback fixtures. It requires local loopback sockets, Node, Python 3 and a Go toolchain. It parses the JSON and XML reports and checks request-scoped capability propagation under concurrent traffic.
- For the [verified banking recipes](../examples/resilience/recipes/README.md) alone, run `make build && python3 tests/cli/recipes.py`. This part of `make smoke-cli` compares two fresh runs of each recipe and control, including application assertions, proxy outcomes, diagnostic guidance, report agreement and listener cleanup.
- `make verify`, `make web-verify`, `make smoke-managed smoke-resilience smoke-browser`, `make vuln`, and `make workload benchmark` cover compatibility with the earlier checkpoints.
- Validate a workflow run locally with `sh examples/ci/run.sh ecommerce REPORT_DIR`. The GitHub Actions example builds from the checked-out SHA and uploads only the generated reports, then gates on the captured test exit status. [CI guide](ci-resilience.md)

## Checkpoint F

- Run `make verify web-verify`, `go mod verify`, `go mod tidy -diff`, `make vuln`, and `npm --prefix web audit`. Real network integration tests need the ability to bind numeric loopback sockets.
- Run `CGO_ENABLED=0 make smoke-cli smoke-managed smoke-resilience smoke-browser`. On macOS, the default browser runner uses installed Chrome. See the [platform report](platform-compatibility.md) for the alternative engines.
- From the repository root, install the pinned compatibility harness with `npm --prefix tests/browser/compat ci --ignore-scripts --no-audit --no-fund`. Run `tests/browser/compat/node_modules/.bin/playwright install chromium firefox webkit` and then `STRESSWIRE_BROWSER_ENGINE=webkit make smoke-browser`. Substitute `chromium` or `firefox`. On Linux CI the workflow installs browser runtime prerequisites first. To record screenshots set `STRESSWIRE_RESILIENCE_SCREENSHOTS` and `STRESSWIRE_SCREENSHOT`.
- Run `python3 scripts/smoke-onboarding.py` on macOS or Linux to exercise local source installation, fresh projects, both suite outcomes, JSON and XML report parsing, and process cleanup.
- Run matched samples from a frozen archive and the candidate based on the [performance report](performance-report.md). Copy the physical `web/node_modules` to an archived checkout for offline comparison. Symlinked dependencies can change Vite asset source paths in the manifest.
- Generate and check the [candidate archives](distribution.md). Use the provided Docker smoke where a daemon and the pinned base image are available.

## Checkpoint G1

- Run `python3 scripts/smoke-onboarding.py` on macOS and Linux, or `python scripts/smoke-onboarding.py` on Windows. The smoke installs Stresswire, validates a fresh project, checks passing and failing exit codes, parses both report formats, and checks standalone listener cleanup.
- Run `actionlint` from the repository root before pushing workflow changes. The [release platform matrix](../.github/workflows/platforms.yml) verifies native Go tests and onboarding on five runner labels. Its Linux amd64 job builds all five release archives from the checkout and verifies `SHA256SUMS`.
- Review hosted job allocation and execution against the actual commit SHA. See the [Checkpoint G1 report](checkpoint-g1-report.md) for observed runs, local commands and pending approval.

## Guided authoring browser coverage

After `make build` and the browser harness installation above, run `node tests/browser/authoring.mjs` with Chrome and Go installed. It exercises both 1440 × 960 and 390 × 844 layouts with disposable state and the synthetic banking application. It compares all three saved example definitions with imported E4 YAML, exercises negative controls and a direct application case, and checks invalid evidence, private activation and request counts. The existing `make smoke-browser` journey covers legacy editing, conflicts, YAML transfer, cancellation and restart.

Set `STRESSWIRE_CAPTURE_DIR=dist/u2/review/after` to capture screenshots. For comparison, pass `--baseline` and set `STRESSWIRE_BINARY` to a separate pre-U2 executable and a different capture directory. The baseline intentionally records the old status-only workflow. For pages with sticky actions, the harness also captures the actual viewport before extending the height to show all fields.

## Results and evidence browser coverage

The same authoring journey runs nine experiments per viewport, including an intent-free legacy definition and a mixed suite. It checks the visible status, fault, dispatch and recovery evidence against the stored results, expands steps with the keyboard, compares JSON downloads with the report API and follows paged history back to an earlier revision. Use `STRESSWIRE_CAPTURE_DIR=dist/u3/after` for screenshots. Repeat with `--before-results`, a U2 executable in `STRESSWIRE_BINARY` and a separate capture directory for comparison. That switch skips U3 presentation checks on the earlier console.

Use `make smoke-browser` for cancellation, stream reconnect, restart retention and editing regressions. Use `CGO_ENABLED=0 make smoke-cli` to check the E4 controls against JSON, JUnit and command exit codes. The Go verified-intent tests exercise pending requests, sampling and capture overflow.

For U3 closure, run `node tests/browser/authoring.mjs` after rebuilding the binary. Hosted CI uses Playwright Chromium with `STRESSWIRE_BROWSER_ENGINE=chromium`. The desktop and compact journeys count summary and detail requests on two history pages, compare downloaded JUnit with the CLI output, inspect a sampled traffic completion and check that unsuccessful verified cases display intent without a verified claim. Leave `STRESSWIRE_CAPTURE_DIR` unset to run these checks without capturing screenshots. `go test ./internal/management ./internal/storage -run 'Test(OpenAPIResilience|UpgradeVersionOneAndRecoverAbandonedRun)$'` exercises the additive endpoints, legacy summaries and lookup boundaries including rollover and request ID reuse.

## Release candidates after v0.1.0

- Push a stabilization or release branch to run standard CI and the native release verification workflow. The native workflow also supports manual dispatch with an optional candidate version.
- Use the exact commit’s candidate artifact and native smoke results. The workflow builds the five archives once, checks their hashes and verifies the downloaded archive on each supported native target. A run creates temporary CI artifacts for review.
- To repeat the native archive check with the same fixtures, run `python3 -B scripts/smoke-onboarding.py --archive ARCHIVE --revision SHA --version VERSION --manifest-sha256 DIGEST` from the repository root with its Go toolchain available. Place `SHA256SUMS` beside the archive. Use the reviewed manifest digest and requested version independently. For a commit-named archive supply an empty version. Run the [complete package checks](distribution.md#candidate-verification) before executing downloaded files.

## B1 contract comparisons

Use the [compatibility matrix](compatibility.md) to select focused checks. Run these commands from the repository root with loopback sockets available. The first command compares the 404 case with and without a live-mode assertion, checks admission failures, interrupts a schema upgrade and exercises API contracts. Run the normal full verification gate before acceptance.

```sh
go test -count=1 -v -run 'Test(CLI|MigrationTwo|UpgradeVersion|VerifiedIntent|OpenAPI|BrowserOpenAPI|StreamReplay)' ./cmd/stresswire ./internal/resilience ./internal/storage ./internal/management
make verify
```

For the cross-version check, [verify the published v0.4.0 executable](install.md) for the current host and set STRESSWIRE_V040 to its absolute path. Use Python 3.9 or later without optimization, a private temporary directory and a native console. On Windows use a private NTFS parent for temporary files, append .exe to both build destinations and use PowerShell variable syntax.

```sh
make build
go build -trimpath -o bin/b1-fixture ./examples/resilience
python3 -B tests/cli/upgrade.py "$STRESSWIRE_V040" bin/stresswire bin/b1-fixture
```

The [test](../tests/cli/upgrade.py) uses the released init template, version boundaries and CLI flag inventory. It creates private synthetic state with the old executable, stops it, and copies only the database and any sidecars into separate upgrade and restore directories. The two CLI clients read the same retained records from the current server. The test compares catalog, suites, parsed JSON and JUnit properties and case outcomes, rejects a stale write, makes a new revision and run, and checks restart. The original executable opens the restore copy. Hashes of the untouched source files must still match. After each stop, the test checks SQLite integrity, foreign keys, application ID and schema on disposable copies. It checks all four listeners and removal of the temporary workspace. No installed state or live database is used.

The [Windows upgrade job](../.github/workflows/ci.yml) verifies native amd64, the published archive and executable hashes, then exercises the same procedure with a private console and an operator-only NTFS parent. It inspects live directory, database, WAL, token and other sidecar permissions. Keep the parent private on Windows. The executable inherits these permissions.
