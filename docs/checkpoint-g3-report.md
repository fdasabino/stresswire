# Checkpoint G3 · Release verification and publication

**Published on 11 December 2026 at 19:09:54 UTC.** Stresswire `v0.1.0` is an Apache 2.0 developer preview at **`778e1a514324d960f6bb1edfd0047b31095d536c`**. Remote `main`, `feature/checkpoint-g` and the peeled annotated tag point to that revision. All five original archives passed native hosted execution, including Windows amd64. Native Linux amd64 Docker passed. The public release serves the same six assets with unchanged notes. An unauthenticated download and macOS arm64 quickstart passed. [Public repository](https://github.com/fdasabino/stresswire), [v0.1.0 prerelease](https://github.com/fdasabino/stresswire/releases/tag/v0.1.0)

## Hosted verification of the exact source

| Workflow | Conclusion at `778e1a5` |
| --- | --- |
| [CI](https://github.com/fdasabino/stresswire/actions/runs/48850271990) | **Passed.** Linux Go tests, race detection, fuzzing, managed and resilience smoke, CLI and frontend checks passed. Managed smoke distinguished injected and genuine 503s and recovered state after restart and forced termination. Chromium, Firefox and WebKit passed. Go and npm scans reported zero findings. |
| [Native platform matrix](https://github.com/fdasabino/stresswire/actions/runs/48850271968) | **Passed.** All five runners checked the Go host OS and architecture and passed the full Go suite and source-installed CLI smoke. The Linux amd64 packaging step verified checksums for its independently built unversioned archives. |
| [Resilience example, passing checkout](https://github.com/fdasabino/stresswire/actions/runs/48850312245) | **Passed.** Exit `0` after report upload. The downloaded JSON says `passed` and cleanup released. JUnit has 10 cases, zero failures and zero errors. [Reports](https://github.com/fdasabino/stresswire/actions/runs/48850312245/artifacts/16559315110) |
| [Resilience example, deliberate banking failure](https://github.com/fdasabino/stresswire/actions/runs/48850308036) | **Expected failure.** The assertion failed, both reports uploaded, and the gate exited `1`. JSON says `failed` and cleanup released. JUnit has four cases, one failure and zero errors. [Reports](https://github.com/fdasabino/stresswire/actions/runs/48850308036/artifacts/16558285550) |

| Native target | Allocated runner and observed OS | Source result |
| --- | --- | --- |
| macOS arm64 | `macos-15`, macOS 15.8.3 | Passed |
| macOS amd64 | `macos-15-intel`, macOS 15.8.3 | Passed |
| Linux amd64 | `ubuntu-24.04`, Ubuntu 24.04.5 LTS | Passed |
| Linux arm64 | `ubuntu-24.04-arm`, Ubuntu 24.04.5 LTS | Passed |
| Windows amd64 | `windows-2025`, Windows Server 2025 Datacenter build 26100 | Passed, including SQLite recovery, managed cancellation and installed CLI exits `0` and `1` with reports and cleanup. |

The [G2 review](checkpoint-g2-report.md#verification-checks) records `make verify`, advisory checks and benchmarks for this same revision. Each of the two synthetic workloads processed 10,000 asserted requests, with 9,221 forwarded, 779 injected and 2,500 genuine upstream errors. No performance testing was repeated for G3 because the candidate code is identical.

## Original packaged executables and native Docker

The [native package verification run](https://github.com/fdasabino/stresswire/actions/runs/48852599085) passed on the separate private `verify/v0.1.0-packaged` branch at harness revision `d4ceb59d4921560d4250fed7e01e554462032742`. Its source checkout and synthetic fixture were pinned to candidate `778e1a5`. The binaries came from the existing draft archives. Each job checked the original manifest and archive SHA-256, the extracted executable digest, and CLI metadata including `v0.1.0`, the full revision and `modified: false`. Every original executable returned exit `0` for fallback and recovery and exit `1` for the deliberate assertion failure. Each passed JSON and JUnit validation and released its listener after both runs.

| Archive | Native execution evidence |
| --- | --- |
| Windows amd64 | **Passed** on Windows Server 2025 Datacenter, build 26100. The original archive SHA-256 was `38404e458002bf9ef81207606223665e8f7041395bf94b09952b6d83e1b8e583` and the executable SHA-256 was `f57d07acbb74dd4d29a44be855e5868952a3943f994335a8a4052984f28e1b55`. The passing JUnit report had 15 cases and zero failures or errors. The deliberate failure report had four cases, one assertion failure and zero errors. Both JSON reports recorded cleanup released. [Windows job](https://github.com/fdasabino/stresswire/actions/runs/48852599085/job/150221887723) |
| macOS amd64 | **Passed** on a native Intel macOS runner. [Intel job](https://github.com/fdasabino/stresswire/actions/runs/48852599085/job/150221887544) |
| macOS arm64 | **Passed** on a native arm64 macOS runner. [Apple Silicon job](https://github.com/fdasabino/stresswire/actions/runs/48852599085/job/150221887604) |
| Linux arm64 | **Passed** on a native aarch64 Ubuntu runner. [Linux arm64 job](https://github.com/fdasabino/stresswire/actions/runs/48852599085/job/150221887443) |
| Linux amd64 | **Passed** on a native x86-64 Ubuntu runner, with an additional native Docker verification. [Linux amd64 job](https://github.com/fdasabino/stresswire/actions/runs/48852599085/job/150221887620) |

The Linux amd64 job confirmed an x86-64 host and Docker daemon and a `linux/amd64` image. It built the image locally from `gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`. The image's executable matched the original extracted binary byte for byte with SHA-256 `a577ff5bf44dd9f2e5d238060fc3115984910ce640b0794c7f88c5c095764c05`. UID/GID 65532, a read-only root, dropped capabilities, isolated networking and the absence of published ports were verified. The smoke rejected a non-loopback management binding, authenticated to loopback management, checked both resilience outcomes and report formats, and confirmed SIGTERM exit `0` and container cleanup. This native result is separate from the earlier G3 amd64 emulation result on an arm64 Docker host.

### Private delivery and final staging

An authenticated transfer-only job used the private prerelease draft. Its job-scoped token had repository Contents write permission to read the unpublished draft. That job verified all six pinned SHA-256 digests and handed the archives to execution jobs through a private, one-day Actions artifact. The native execution jobs had read-only repository permissions. [Transfer job](https://github.com/fdasabino/stresswire/actions/runs/48852599085/job/150221772318), [release asset API](https://docs.github.com/en/rest/releases/assets#get-a-release-asset)

After the Windows job passed, remote `main` fast-forwarded from `df061e5f7e653ee1952466e022fd8327704b7f95` to the exact candidate. The annotated tag object is `c0b5ecd34b2dd34e520920036c7b422cdc1813ef` and peels to the same candidate. A fresh authenticated download after the fast-forward verified every original digest and the exact six-file inventory. Read-back confirmed private repository visibility, draft and prerelease flags, and release notes matching the locked revision. That same release and its original files were published. [Published prerelease](https://github.com/fdasabino/stresswire/releases/tag/v0.1.0)

The automatic post-fast-forward CI also completed successfully at the exact candidate SHA on `main`. [Main CI](https://github.com/fdasabino/stresswire/actions/runs/48852937611)

## Final release assets

Original assets under `dist/checkpoint-g2-v0.1.0/` were reused. The locked release description keeps its conservative Windows, browser and container wording. Native archive and Docker evidence is recorded above. [Release description](release-notes-v0.1.0.md)

| Asset | SHA-256 |
| --- | --- |
| `stresswire-v0.1.0-darwin-arm64.tar.gz` | `6bb4ffa8c7c05904f15ae896eaa091ea9dc6ffd83ac9ede68f30f5c33bffe165` |
| `stresswire-v0.1.0-darwin-amd64.tar.gz` | `57757c1f71e64f2d4eb5f0cd926c2eca85bb8d5caebdc48c854fc2e8045f9f75` |
| `stresswire-v0.1.0-linux-amd64.tar.gz` | `686c2489c5dd6035b34ed2dd8adfa090151d41dc88662b0d6cccc5268b587531` |
| `stresswire-v0.1.0-linux-arm64.tar.gz` | `a109d20e6435e8ef26b55c5e8c19798f04f06ee128203aa04d33a408dcdc4385` |
| `stresswire-v0.1.0-windows-amd64.zip` | `38404e458002bf9ef81207606223665e8f7041395bf94b09952b6d83e1b8e583` |
| `SHA256SUMS` | `7f73ef5f369d4ce6da3930ad7b7172802aba24c1026be7e5efdb506139765fa8` |

## Reviewed disclosure inventory

| Classification | Surface and finding |
| --- | --- |
| Reviewed | The original repository review covered `main`, `feature/checkpoint-g` and `imgbot`. The ImgBot branch and sole closed PR concern optimisation of 14 synthetic design screenshots. There were zero issues and no releases before the authorised private draft. GitHub detects Apache 2.0. |
| Reviewed | Before cutover, the signed-in wiki UI displayed **Create the first page**, confirming the wiki was empty. The wiki was then disabled. |
| Reviewed | Six synthetic Actions artifacts had been downloaded and inspected before the private delivery run. Each contains only its documented synthetic JSON and JUnit reports. No credential-shaped or personal-path matches were found in those files. |
| Reviewed | Publication preflight scanned all 21 available archives from 24 Actions runs for credential patterns, personal email addresses and non-runner macOS home paths. The scan had zero matches. The prior Git history scan reported only the three known fixed synthetic credential fixtures. |
| Approved disclosure | The operator accepted the existing Git author and tag metadata and the historical design-review URLs. Original history and checkpoint tags were retained. |
| Unavailable, accepted | The same three historical workflow records returned HTTP 404 for logs. Their metadata was available and each had zero allocated jobs. The operator accepted this residual uncertainty. |
| Removed before cutover | The temporary private package transfer artifact was deleted, then its endpoint returned HTTP 404. The six reviewed synthetic report artifacts remained in the post-cutover inventory. |
| Removed before cutover | The temporary `verify/v0.1.0-packaged` branch was deleted after saving a local Git bundle, the job metadata and the logs. The hosted run remained publicly reachable. Public branches are `main`, `feature/checkpoint-g` and `imgbot`. [Retained native package run](https://github.com/fdasabino/stresswire/actions/runs/48852599085) |

Windows ACL enforcement, console-control shutdown and automatic browser launch remain outside the verified scope. Use a private local NTFS directory with operator-managed ACLs. Native Safari, assistive-technology coverage and mid-run browser-session expiry remain deferred. The reported tests establish only the configured assertions and available evidence.

## Public cutover and repository settings

The operator approved the settings, visibility change and release publication. The repository reported private at preflight and public after cutover. The release retained its ID, six asset IDs, notes, annotated tag and prerelease status. GitHub reports the release as published and excludes it from **Latest**. [Public release](https://github.com/fdasabino/stresswire/releases/tag/v0.1.0)

- Issues are enabled. Wiki, Discussions and Pages are disabled. The approved description and all nine topics were confirmed after cutover.
- GitHub Actions defaults to read-only. Actions cannot approve pull requests. The existing job-level permissions in the locked workflows still apply.
- `main` blocks force pushes and deletion, applies protection to administrators and requires GitHub Actions checks `verify` and `browsers`. It allows merges without an independent review or mandatory refresh against the tip of `main`.
- Dependency vulnerability alerts and Dependabot security updates are enabled. GitHub reported zero open Dependabot alerts at cutover.
- Private vulnerability reporting was enabled immediately after the visibility check and verified before and after publishing. The signed-out Security Advisories page displayed the reporting link, and the report route was reachable through GitHub. No test submission was made. [Security policy](https://github.com/fdasabino/stresswire/security/policy), [Security Advisories](https://github.com/fdasabino/stresswire/security/advisories)

## Independent public onboarding

The public repository, rendered README, source page and release page opened in an unauthenticated environment. A fresh HTTPS clone with Git credential helpers and system and global Git configuration disabled checked out `main` at the locked SHA. It confirmed the annotated tag object and peeled commit. All six files downloaded through their public release URLs. The downloaded `SHA256SUMS` matched the pinned digest above, and all five archives matched its entries. GitHub's published asset inventory matched the resulting six files and byte counts.

On macOS arm64, the original downloaded executable was extracted and installed in a temporary directory. `stresswire version --json` returned `v0.1.0`, `darwin/arm64`, Go `1.27.5`, the full locked revision and `modified: false`. Its binary SHA-256 matched `BUILDINFO.json`. The archive included the Apache 2.0 licence, third-party notices and SPDX inventory.

The README quickstart used `go run ./examples/resilience` from the anonymous clone and the installed binary to run `fallback-and-recovery`. With fresh Go caches, install and execution took 5.2 seconds after download and clone. The command exited `0`, JSON recorded `passed` and cleanup `released`, and JUnit recorded 15 cases with zero failures and zero errors. The proxy and fixture ports 8080, 8091 and 8092 were released. Local records are under `dist/checkpoint-g2-evidence/publication/anonymous/`.

No new material security or privacy findings appeared during preflight or public verification.
