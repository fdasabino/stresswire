# Checkpoint G1 · Release candidate and hosted verification

## Executive summary

**Verified.** Checkpoint F is preserved at `df061e5f7e653ee1952466e022fd8327704b7f95` with the local annotated `checkpoint-f` tag. The private GitHub repository exists and Checkpoint F passed hosted Linux CI. Five local developer preview archives were rebuilt from the reviewed G1 tooling commit `4a901650965a3742bba43402a726c2970c157af5`. Their checksums, SPDX inventories and licence files passed inspection. The Linux arm64 Docker candidate passed proxy, resilience, persistence and shutdown checks.

**Awaiting authorisation.** The corrected G1 workflow needs a private push of `feature/checkpoint-g` and `checkpoint-f`. The proposed `v0.1.0` version and use of Apache 2.0 for public distribution await operator confirmation. Public tagging and publication are deferred. G1 work is limited to release tooling, verification and documentation. [Draft developer preview notes](release-notes-v0.1.0.md)

## Checkpoint F baseline and Git repository

- The existing Checkpoint F commit matched `main`, `feature/checkpoint-f`, the local `origin/main`, and GitHub's live `main`. Reviewed the changes since `checkpoint-e`, including the final chart and browser harness changes, the SQLite process-exit tests and the release tooling. The local tag points to the existing commit. `feature/checkpoint-g` was created from that tag, with each G1 commit appended normally.
- The starting index and working tree were clean. Reviewed the baseline tree and staged G1 paths for credential and token markers, private databases, sensitive configuration, executable output, benchmark files, browser profiles and absolute local paths. The review found no such tracked artifacts. Embedded console assets and synthetic design screenshots are intentional. Existing ignored output under `dist/` and `bin/`, Go benchmark binaries and the local dependency directories stayed outside the Git index.
- GitHub CLI authenticated as `fdasabino`. GitHub reported `fdasabino/stresswire` as **private**, with default branch `main` and Actions enabled. `origin` already uses `https://github.com/fdasabino/stresswire.git`. The remote already has `checkpoint-a` through `checkpoint-e`, including `checkpoint-d2`. The G1 branch and `checkpoint-f` are local and await an approved push.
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
| G1 · corrected workflows | **Awaiting authorisation.** Local workflow validation and equivalent checks passed where executable here. Hosted job allocation and results for G1 remain pending. The existing Resilience example workflow keeps its PR/manual triggers and report upload and exit gate. |

The corrected [platform workflow](../.github/workflows/platforms.yml) runs on pushes to `feature/checkpoint-g` and supports manual dispatch. Every platform checks the Go host OS and architecture before running the full CGO-free Go suite, including managed startup, SQLite restart and crash recovery, graceful shutdown, standalone and managed CLI, and embedded asset delivery. The same source-install smoke checks pass/fail exit codes and parses both report formats on each platform. Linux amd64 alone builds and checks the five cross-platform archives. Regular Linux CI retains race detection, fuzzing, managed and CLI smoke, browser testing, reproducible frontend output and vulnerability scans. Checkpoint tag pushes do not repeat regular CI. GitHub lists all five labels as standard private-repository runners. Actual G1 runner allocation, quota and execution can be observed after the push. [GitHub context rules](https://docs.github.com/en/actions/reference/workflows-and-actions/contexts#context-availability), [private runner labels](https://docs.github.com/en/actions/reference/runners/github-hosted-runners#standard-github-hosted-runners-for-private-repositories)

## Platform compatibility matrix

| Target | Runner label | G1 archive | Runtime evidence and status |
| --- | --- | --- | --- |
| macOS arm64 | `macos-15` | Verified | **Verified locally.** Native full Go tests and race checks, CLI and managed smoke, Chrome, and validation from the extracted archive. Hosted job pending. |
| macOS amd64 | `macos-15-intel` | Verified | **Partially verified.** Rosetta executed the packaged CLI and passing banking suite with JSON and JUnit. Native Intel job pending. |
| Linux amd64 | `ubuntu-24.04` | Verified | **Verified for F.** Native hosted CI and browser jobs passed. The G1 native job and hosted packaging step are pending. |
| Linux arm64 | `ubuntu-24.04-arm` | Verified | **Partially verified.** The packaged runtime passed Docker checks in an arm64 Linux VM without CPU emulation. The full hosted suite is pending. |
| Windows amd64 | `windows-2025` | Verified | **Cross-compiled.** Native execution, local ACL behaviour, browser launch and OS console-control shutdown are pending. |

On POSIX, the reviewed tests cover private file modes, nonregular state files and process interruption. Windows retains regular-file checks and requires the operator to provision a private NTFS directory with appropriate ACLs. On Windows, the Go CLI fixture covers context cancellation and the Go managed test exercises graceful shutdown through cancellation. Go cannot send `os.Interrupt` to a Windows child, so actual console-control delivery requires its own check. [Go process signals](https://go.dev/src/os/exec.go), [Windows signal semantics](https://go.dev/src/os/signal/doc.go), [security review](security-review.md)

## Docker verification

**Verified on Linux arm64.** Docker CLI 29.10.1 was installed. Its daemon was stopped at first, then `docker desktop start` brought up a Linux arm64 VM. Built `stresswire-checkpoint-g1:local` using `gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`. BuildKit warned about the absent default base argument. The supplied immutable base resolved and the build succeeded. [Build and smoke commands](distribution.md#docker)

- The image ran with UID/GID 65532, read-only root filesystem, dropped capabilities, isolated loopback and no published ports. The smoke rejected a non-loopback management binding, checked authenticated status and ran the banking suite twice to verify streamed JSON and JUnit independently.
- A separate disposable-volume probe forwarded requests through the managed proxy, observed HTTP 401 without a token and HTTP 403 for a wrong Host, and retrieved the embedded console. A second container started from the same private volume without seed YAML and retained revision 1 and its route. Both engines and the fixtures exited 0 after SIGTERM. Test containers and the temporary volume were removed. The image remains local.

## Candidate metadata, packaging and integrity

- Built five CGO-free archives from the clean commit `4a901650965a3742bba43402a726c2970c157af5` before the report commit. Runtime, API and frontend source match F. The archives use `stresswire-4a901650965a-<os>-<arch>` with `.tar.gz` for macOS/Linux and `.zip` for Windows. The candidate CLI reports Go `1.27.5`, platform, full revision and `modified: false`. Text mode identifies a development build. An isolated modified-checkout build used the `-local` archive marker and reported `modified: true`.
- Management remains `/api/v1` with API version `v1` and OpenAPI document version `1.2.0`. These identifiers are independent of the proposed product version.
- Verified all five `SHA256SUMS` entries and the executable hashes in `BUILDINFO.json` and the SPDX inventories. All five SPDX files validated against the official SPDX 2.3 schema. Each archive contains the existing Apache 2.0 project licence, the upstream Go licence and patent notice, embedded browser notices and licences for linked Go modules. The Docker executable SBOM has separate scope from the distroless base image inventory. A second macOS arm64 build reproduced the binary and archive byte for byte. [SPDX schema](https://github.com/spdx/spdx-spec/blob/v2.3.1/schemas/spdx-schema.json), [licence inventory](release-readiness.md)
- Archives, checksums and staged image inputs are in the ignored `dist/checkpoint-g1/` directory. Local evidence is in `dist/checkpoint-g1-evidence/`.

## Confirmed defects and remediation

| Defect | Remediation and evidence |
| --- | --- |
| The F platform workflow used a context unavailable at job scope. | Removed the job-level `runner.temp` reference. The reusable onboarding harness owns its temporary installation path. `actionlint` reports the old error and passes the corrected workflow. |
| The onboarding harness selected on a subprocess pipe, which Windows cannot use with Python's default selector. | Read a bounded readiness signal from a local file and use explicit Windows `.exe` names. Native macOS passed. Windows execution remains a hosted gate. [Python selectors](https://docs.python.org/3/library/selectors.html) |
| The Docker smoke tried to copy reports out of a tmpfs mount. | Streamed JSON and JUnit directly and checked both processes' exit status. The corrected image smoke passed. [Docker copy limitations](https://docs.docker.com/reference/cli/docker/container/cp/) |
| The Homebrew toolchain stores Go's licence above `GOROOT`, so the builder copied only the patent notice. | Recognise the Homebrew layout and fail when the Go licence is missing. Confirmed Homebrew's licence matches the upstream Go 1.27.5 file and verified it in every regenerated archive. [Go 1.27.5 licence](https://github.com/golang/go/blob/go1.27.5/LICENSE) |

## Remaining release blockers and operator actions

1. **Awaiting authorisation.** Approve pushing the reviewed branch and the single `checkpoint-f` tag to the existing private repository. Repository creation and visibility changes are unnecessary. The push should be limited to these two refs.

   ```sh
   git merge-base --is-ancestor checkpoint-f feature/checkpoint-g && \
     test "$(gh repo view fdasabino/stresswire --json visibility --jq .visibility)" = PRIVATE && \
     git push --atomic -u origin \
       refs/heads/feature/checkpoint-g:refs/heads/feature/checkpoint-g \
       refs/tags/checkpoint-f:refs/tags/checkpoint-f
   ```

2. **Blocked pending the private push.** Record the results against the pushed SHA, including assigned platform runners and any platform-specific failures. Inspect the example report upload on an authorised PR or workflow dispatch. Address confirmed failures before expanding the support claims.

   ```sh
   gh run list --repo fdasabino/stresswire --branch feature/checkpoint-g \
     --commit "$(git rev-parse feature/checkpoint-g)"
   gh run watch RUN_ID --repo fdasabino/stresswire --exit-status
   gh run view RUN_ID --repo fdasabino/stresswire --json jobs,conclusion,headSha,url
   ```

3. **Awaiting authorisation.** Confirm `v0.1.0`, Apache 2.0 for public distribution, and the platform support wording once hosted evidence is available. The final public build metadata and artifacts require the approved release revision.
4. **Deferred.** Native Safari and assistive-technology checks, timed browser-session expiry during an active run, Windows ACL and console-event verification, Docker on Linux amd64, and any public tag, image publication or GitHub release. Any limitations affecting the prospective support claims belong in the approved release notes.
