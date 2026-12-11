# Checkpoint G1 · Release candidate and hosted verification

## Executive summary

**Verified.** Checkpoint F is preserved at `df061e5f7e653ee1952466e022fd8327704b7f95` with the annotated `checkpoint-f` tag in the private repository. G1 passed native hosted Go and CLI checks on all five target platforms. Five local developer preview archives were rebuilt from the reviewed commit `886fc7a9b928e991cc509a8829bb2089d2752f19`. Their checksums, SPDX inventories and licence files passed inspection. The Linux arm64 Docker candidate passed proxy, resilience, persistence and shutdown checks. The hosted resilience example demonstrated both a successful gate and an assertion failure whose JSON and JUnit reports survived upload.

**Confirmed.** The operator selected `v0.1.0` as the proposed first developer preview and Apache 2.0 as the intended public project licence. Public tagging and distribution require separate approval. G1 work is limited to release tooling, verification and documentation. [Draft developer preview notes](release-notes-v0.1.0.md)

## Checkpoint F baseline and Git repository

- The existing Checkpoint F commit matched `main`, `feature/checkpoint-f`, the local `origin/main`, and GitHub's live `main`. Reviewed the changes since `checkpoint-e`, including the final chart and browser harness changes, the SQLite process-exit tests and the release tooling. The local tag points to the existing commit. `feature/checkpoint-g` was created from that tag, with each G1 commit appended normally.
- The starting index and working tree were clean. Reviewed the baseline tree and staged G1 paths for credential and token markers, private databases, sensitive configuration, executable output, benchmark files, browser profiles and absolute local paths. The review found no such tracked artifacts. Embedded console assets and synthetic design screenshots are intentional. Existing ignored output under `dist/` and `bin/`, Go benchmark binaries and the local dependency directories stayed outside the Git index.
- GitHub CLI authenticated as `fdasabino`. GitHub reported `fdasabino/stresswire` as **private**, with default branch `main` and Actions enabled. `origin` uses `https://github.com/fdasabino/stresswire.git`. The reviewed atomic push added `feature/checkpoint-g` and the annotated `checkpoint-f` tag. After the operator's final authorisation, the same atomic push advanced the branch to `886fc7a` and confirmed the existing tag. The remote `main` pointed to `df061e5` at read-back.
- The module already uses `github.com/fdasabino/stresswire`. `go list -m`, `go mod verify` and `go mod tidy -diff` passed. No module migration or dependency change was needed.

### Local verification

| Check | Result |
| --- | --- |
| `make verify` | Exit 0 on native macOS arm64 from the F source. Formatting, vet, unit and integration suites, race detection, six fuzz targets and build passed. |
| `make web-verify` | Exit 0. Type checking, frontend tests, OpenAPI type generation and embedded asset reproducibility passed. |
| `CGO_ENABLED=0 make smoke-cli smoke-managed smoke-resilience smoke-browser` | Exit 0. The CLI covered passing and deliberately failing cases with both report formats and the Go, Node.js/TypeScript and Python propagation recipes. Managed smoke observed 200 responses, an injected 503, a genuine upstream 503 and SQLite revision recovery. Chrome covered the embedded console, session and stream lifecycle and retained history after restart. |
| `make vuln`, `npm --prefix web audit`, `npm --prefix tests/browser/compat audit` | Exits 0. The available Go and npm advisory sources reported zero findings in these scans. |
| `make workload benchmark` | Exits 0 on Apple M5, macOS 27.2.1, Go 1.27.5. Each of the two loopback workloads processed 10,000 asserted requests with 9,221 forwarded, 779 injected and 2,500 genuine upstream errors. Benchmarks used three one-second samples. The runs establish the baseline for these synthetic fixtures. |
| Local G1 checks | `actionlint` 1.7.12, `git diff --check`, shell and Python syntax checks, `CGO_ENABLED=0 go test -timeout 90s ./...` and source onboarding passed. Onboarding covered `version`, `init`, `validate`, exits 0 and 1, JSON and JUnit and listener cleanup. |

The initial sandbox run could not write the default Go cache or bind all test sockets. The final checks used a writable cache and a mode that permitted synthetic loopback listeners and advisory lookups.

## Hosted CI results

| Revision and run | Observed result |
| --- | --- |
| F · [CI run 48827529922](https://github.com/fdasabino/stresswire/actions/runs/48827529922) | **Verified.** The native Linux amd64 verification job used Ubuntu 26.04 from `ubuntu-latest`. Module integrity, Go race and fuzz suites, managed and resilience smoke, vulnerability scans, frontend reproducibility and CLI smoke passed. The Ubuntu 24.04 browser job passed Playwright Chromium, Firefox and WebKit. |
| F · [platform workflow run 48827522017](https://github.com/fdasabino/stresswire/actions/runs/48827522017) | **Blocked at workflow validation.** GitHub reported failure with zero jobs. `actionlint` reproduces the invalid use of `runner.temp` in job-level `env`. |
| G1 · [first CI run 48841756527](https://github.com/fdasabino/stresswire/actions/runs/48841756527) | **Verified** at `33efdba`. Both the native Ubuntu 24.04 Linux amd64 verification job and the three-engine browser job passed. The Go and npm scans reported zero findings. |
| G1 · [first platform run 48841756628](https://github.com/fdasabino/stresswire/actions/runs/48841756628) | **Partially verified.** GitHub allocated all five standard private runner labels. Both Mac jobs and both Linux jobs passed, including Linux amd64 packaging and checksums. The [Windows job](https://github.com/fdasabino/stresswire/actions/runs/48841756628/job/150183327283) exposed an invalid test filename. |
| G1 · [Resilience example run 48841842158](https://github.com/fdasabino/stresswire/actions/runs/48841842158) | **Verified.** The checkout fixture passed and its workflow exit gate succeeded. Downloaded the [private artifact](https://github.com/fdasabino/stresswire/actions/runs/48841842158/artifacts/16554147028) and parsed both reports. JSON reported `passed` and `cleanup: released`. JUnit contained 10 cases with zero failures and errors. |
| G1 · [platform rerun 48842340695](https://github.com/fdasabino/stresswire/actions/runs/48842340695) | **Verified** at `427fb2f`. All five native platforms passed the CGO-free Go suite and installed CLI smoke. The Linux amd64 job built all five archives and verified their checksums. |
| G1 · [CI rerun 48842340687](https://github.com/fdasabino/stresswire/actions/runs/48842340687) | **Verified** at `427fb2f`. Native Linux verification and browser jobs passed after the fixture fix. |
| G1 · [checkout success 48844862522](https://github.com/fdasabino/stresswire/actions/runs/48844862522) | **Verified** at `886fc7a`. The gate exited 0 after uploading JSON and JUnit. The downloaded JSON says `passed` and `cleanup: released`. JUnit has 10 cases, zero failures and zero errors. [Private artifact](https://github.com/fdasabino/stresswire/actions/runs/48844862522/artifacts/16555321374) |
| G1 · [deliberate banking failure 48844858651](https://github.com/fdasabino/stresswire/actions/runs/48844858651) | **Verified** at `886fc7a`. The `status_equals` assertion failed, both reports uploaded, and the final gate exited 1. Downloaded JSON says `failed` and `cleanup: released`. JUnit has four cases, one failure and zero errors. The workflow's `failure` conclusion is the expected result of this verification. [Private artifact](https://github.com/fdasabino/stresswire/actions/runs/48844858651/artifacts/16556255360) |
| G1 · [final platform run 48844818962](https://github.com/fdasabino/stresswire/actions/runs/48844818962) | **Verified** at `886fc7a`. GitHub assigned five native runners. All five passed their host OS and architecture check, CGO-free Go suite and installed CLI smoke. Linux amd64 built and verified the checksums of all five archives. |
| G1 · [final CI run 48844818961](https://github.com/fdasabino/stresswire/actions/runs/48844818961) | **Verified** at `886fc7a`. Native Linux Go, race, fuzz, managed and resilience smoke, CLI and frontend checks passed. Managed smoke recovered the catalog after graceful restart and forced termination. The Go and npm scans reported zero findings, and the browser job passed Chromium, Firefox and WebKit. |

The final documentation-only commit records results from `886fc7a` and uses `[skip ci]` to avoid another matrix run for Markdown edits.

The corrected [platform workflow](../.github/workflows/platforms.yml) runs on pushes to `feature/checkpoint-g` and supports manual dispatch. Every platform checks the Go host OS and architecture before running the full CGO-free Go suite, including managed startup, SQLite restart and crash recovery, graceful shutdown, standalone and managed CLI, and embedded asset delivery. The same source-install smoke checks pass/fail exit codes and parses both report formats on each platform. Linux amd64 builds and checks the five cross-platform archives. Regular Linux CI runs race detection, fuzzing, managed and CLI smoke, browser testing, reproducible frontend output and vulnerability scans. GitHub allocated all five standard private-repository runner labels. [GitHub context rules](https://docs.github.com/en/actions/reference/workflows-and-actions/contexts#context-availability), [private runner labels](https://docs.github.com/en/actions/reference/runners/github-hosted-runners#standard-github-hosted-runners-for-private-repositories)

## Platform compatibility matrix

| Target | Allocated runner label and logged OS | G1 archive | Runtime evidence and status |
| --- | --- | --- | --- |
| macOS arm64 | `macos-15`, macOS 15.8.3 | Verified | **Verified.** Native hosted Go tests and onboarding, plus local race checks, CLI and managed smoke, Chrome and validation from the extracted archive. |
| macOS amd64 | `macos-15-intel`, macOS 15.7.9 | Verified | **Verified.** Native hosted Go tests and onboarding. The packaged CLI also passed the banking suite under Rosetta with JSON and JUnit. |
| Linux amd64 | `ubuntu-24.04`, Ubuntu 24.04.5 LTS | Verified | **Verified.** Native hosted CI, browsers, Go tests and onboarding, plus cross-build and checksum verification for all five archives. |
| Linux arm64 | `ubuntu-24.04-arm`, Ubuntu 24.04.5 LTS | Verified | **Verified.** Native hosted Go tests and onboarding. The packaged runtime also passed Docker checks in an arm64 Linux VM. |
| Windows amd64 | `windows-2025`, Windows Server 2025 Datacenter build 26100 | Verified | **Verified for hosted Go and CLI checks.** Native Go tests and onboarding passed after the fixture fix. ACL behaviour, browser launch and OS console-control shutdown remain unverified. |

On POSIX, the tests cover private file modes, nonregular state files and process interruption. On Windows, the native suite covered migration, live database ownership, nonregular SQLite sidecar rejection, and recovery after a child process exited before or after a commit. It also checked managed drain through context cancellation, standalone CLI cancellation and installed CLI exit codes and reports. The operator must provision a private local NTFS state directory with appropriate ACLs. `0600`/`0700` mode checks are POSIX-specific. Windows console-control delivery and native browser launch remain outside the observed checks. [Go process signals](https://go.dev/src/os/exec.go), [Windows signal semantics](https://go.dev/src/os/signal/doc.go), [security review](security-review.md)

## Docker verification

**Verified on Linux arm64.** Docker CLI 29.10.1 was installed. Its daemon was stopped at first, then `docker desktop start` brought up a Linux arm64 VM. Built `stresswire-checkpoint-g1-final:local` from the `886fc7a` candidate using `gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`. BuildKit warned about the absent default base argument. The supplied immutable base resolved and the build succeeded. [Build and smoke commands](distribution.md#docker)

- The image ran with UID/GID 65532, read-only root filesystem, dropped capabilities, isolated loopback and no published ports. The smoke rejected a non-loopback management binding, checked authenticated status and ran the banking suite twice to verify streamed JSON and JUnit independently.
- A separate disposable-volume probe forwarded requests through the managed proxy, observed HTTP 401 without a token and HTTP 403 for a wrong Host, and retrieved the embedded console. A second container started from the same private volume without seed YAML and retained revision 1 and its route. Both engines and the fixtures exited 0 after SIGTERM. Test containers and the temporary volume were removed. The image remains local.

## Candidate metadata, packaging and integrity

- Built five CGO-free archives from clean commit `886fc7a9b928e991cc509a8829bb2089d2752f19`, the same revision used for final hosted verification. The archives use `stresswire-886fc7a9b928-<os>-<arch>` with `.tar.gz` for macOS/Linux and `.zip` for Windows. The candidate CLI reports Go `1.27.5`, platform, full revision and `modified: false`. Text mode identifies a development build. An isolated modified-checkout build during G1 used the `-local` archive marker and reported `modified: true`.
- Management remains `/api/v1` with API version `v1` and OpenAPI document version `1.2.0`. These identifiers are independent of the proposed product version.
- Verified all five `SHA256SUMS` entries and the executable hashes in `BUILDINFO.json` and the SPDX inventories. All five SPDX files validated against the official SPDX 2.3 schema. Each archive contains the existing Apache 2.0 project licence, the upstream Go licence and patent notice, embedded browser notices and licences for linked Go modules. The Docker executable SBOM has separate scope from the distroless base image inventory. A second macOS arm64 build reproduced the binary and archive byte for byte. [SPDX schema](https://github.com/spdx/spdx-spec/blob/v2.3.1/schemas/spdx-schema.json), [licence inventory](release-readiness.md)
- Regenerated archives, checksums and staged image inputs are in the ignored `dist/checkpoint-g1-final/` directory. Local evidence, including the downloaded synthetic reports, is in `dist/checkpoint-g1-evidence/`.

## Confirmed defects and remediation

| Defect | Remediation and evidence |
| --- | --- |
| The F platform workflow used a context unavailable at job scope. | Removed the job-level `runner.temp` reference. The reusable onboarding harness owns its temporary installation path. `actionlint` reports the old error and passes the corrected workflow. |
| The onboarding harness selected on a subprocess pipe, which Windows cannot use with Python's default selector. | Read a bounded readiness signal from a local file and use explicit Windows `.exe` names. The installed CLI smoke passed on native Windows. [Python selectors](https://docs.python.org/3/library/selectors.html) |
| The Docker smoke tried to copy reports out of a tmpfs mount. | Streamed JSON and JUnit directly and checked both processes' exit status. The corrected image smoke passed. [Docker copy limitations](https://docs.docker.com/reference/cli/docker/container/cp/) |
| The Homebrew toolchain stores Go's licence above `GOROOT`, so the builder copied only the patent notice. | Recognise the Homebrew layout and fail when the Go licence is missing. Confirmed Homebrew's licence matches the upstream Go 1.27.5 file and verified it in every regenerated archive. [Go 1.27.5 licence](https://github.com/golang/go/blob/go1.27.5/LICENSE) |
| The Windows SQLite recovery test used `?` in the fixture filename, which Windows rejects before SQLite opens. | Use a Windows-valid filename with a space, `#` and a literal `%23` sequence. Retain the POSIX `?` fixture and verify that SQLite writes to the requested path. The local storage race suite, vet and build passed. The [native Windows rerun](https://github.com/fdasabino/stresswire/actions/runs/48842340695/job/150185438007) passed all Go tests and onboarding. [Windows filename rules](https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file), [SQLite URI filenames](https://sqlite.org/uri.html) |

## Remaining release blockers and operator actions

1. **Awaiting authorisation.** Approve the exact public release revision, support wording, public tag and distribution. The proposed version and intended licence are confirmed. Build the public version from the approved revision and verify its version metadata, archives, checksums and notices before publication.
2. **Partially verified.** Recommend claiming developer-preview verification for CLI and managed operation on native macOS arm64/amd64, Linux amd64/arm64 and Windows amd64. Scope Windows support to an operator-provisioned private local NTFS directory and omit claims about ACL enforcement, console-control delivery and automatic browser launch. Scope container verification to Linux arm64 and browser verification to the tested Chrome and Playwright engines.
3. **Deferred.** Native Safari, assistive-technology checks and timed browser-session expiry during an active run. Docker on Linux amd64 and the outstanding Windows-specific checks are required for broader support claims. A passing resilience run establishes only the configured assertions and available evidence.
