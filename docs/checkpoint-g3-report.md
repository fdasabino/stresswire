# Checkpoint G3 · Final verification and private staging gate

**Private staging complete. NO-GO for public publication until operator approval.** All five original archives passed native hosted execution, including the mandatory packaged Windows amd64 check. Native Linux amd64 Docker also passed. The Apache 2.0 developer preview is `v0.1.0` at **`778e1a514324d960f6bb1edfd0047b31095d536c`**. Remote `main`, `feature/checkpoint-g` and the peeled annotated tag all point to that fixed candidate. The G2 operator-review commit `45121d7` and this report are local. [Private prerelease draft](https://github.com/fdasabino/stresswire/releases/tag/untagged-15f42a04fe2fedd679eb)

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

The [G2 report](checkpoint-g2-report.md#verification-checks) records local `make verify`, advisory checks and benchmarks for this same revision. Each of the two synthetic workloads processed 10,000 asserted requests, with 9,221 forwarded, 779 injected and 2,500 genuine upstream errors. No performance testing was repeated for G3 because the candidate code is identical.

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

After the Windows job passed, remote `main` fast-forwarded from `df061e5f7e653ee1952466e022fd8327704b7f95` to the exact candidate. The annotated tag object is `c0b5ecd34b2dd34e520920036c7b422cdc1813ef` and peels to the same candidate. A fresh authenticated download after the fast-forward verified every original digest and the exact six-file inventory. Read-back confirmed private repository visibility, draft and prerelease flags, and release notes matching the locked revision. No release asset was rebuilt or replaced. [Private prerelease draft](https://github.com/fdasabino/stresswire/releases/tag/untagged-15f42a04fe2fedd679eb)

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

## Operator disclosure inventory

| Classification | Surface and finding |
| --- | --- |
| Reviewed | The original repository review covered `main`, `feature/checkpoint-g` and `imgbot`. The private verification branch was added for package execution. The ImgBot branch and sole closed PR concern optimisation of 14 synthetic design screenshots. There were zero issues and no releases before the authorised private draft. The product description is generic, with no external homepage or topics. GitHub detects Apache 2.0. Discussions and Pages are off. |
| Reviewed | The wiki setting is enabled. Its Git endpoint returned a not-found response. The signed-in web UI displayed **Create the first page**, confirming the current wiki is empty. |
| Reviewed | Six synthetic Actions artifacts had been downloaded and inspected before the private delivery run. Each contains only its documented synthetic JSON and JUnit reports. No credential-shaped or personal-path matches were found in those files. |
| Reviewed | The initial G3 review scanned 18 of 21 Actions run archives for credential patterns, personal email addresses and non-runner macOS home paths. The package verification run and the two additional CI runs were scanned on closure. No matches in the downloadable logs. The Git history scan again reported only the three known fixed synthetic credential fixtures. |
| Operator decision | Existing Git commits and two annotated checkpoint tags carry non-noreply email metadata. Older commits retain design-review URLs removed from the candidate. A visibility change exposes these historical records. Approve disclosure or choose a separate remediation plan. |
| Operator decision | The ruleset and effective-rule endpoints returned empty lists, and neither `main` nor `feature/checkpoint-g` has classic branch protection. Actions are enabled and repository-wide SHA pinning is optional, though candidate workflow actions are pinned. A public visibility flip disables push rulesets and exposes Actions history and logs. Review the intended public repository policy at cutover. [Visibility consequences](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/setting-repository-visibility#changing-from-private-to-public) |
| Operator decision | The private package transfer artifact contains the six original release assets and expires on 12 December 2026 at 18:55 UTC. Recheck retention and decide whether to wait for expiry before changing visibility. [Private transfer artifact](https://github.com/fdasabino/stresswire/actions/runs/48852599085/artifacts/16557662897) |
| Unavailable | The same three historical workflow records returned HTTP 404 for logs. Their run metadata was available and each had zero allocated jobs. |
| Confirm at cutover | Dependency vulnerability alerts are disabled. The private vulnerability reporting and repository security advisories endpoints returned HTTP 404 on the private repository. These responses do not establish a working disclosure channel. Enable and confirm private vulnerability reporting during a separately approved public cutover. [GitHub configuration guidance](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/configure-vulnerability-reporting/configure-for-a-repository) |

Windows ACL enforcement, console-control shutdown and automatic browser launch remain outside the verified scope. Use a private local NTFS directory with operator-managed ACLs. Native Safari, assistive-technology coverage and mid-run browser-session expiry remain deferred. The reported tests establish only the configured assertions and available evidence.

## Final publication approval checklist

Engineering verification and private staging are complete. The remaining decisions are for the operator.

- [ ] Accept disclosure of historical Git author and tag metadata, or authorise a separate remediation plan.
- [ ] Accept disclosure of historical design-review links, or authorise a separate remediation plan.
- [ ] Accept the three historical Actions records that had zero jobs and unavailable logs. Review the current private Actions inventory and the short-lived package transfer artifact before visibility changes.
- [ ] Decide whether to enable dependency vulnerability alerts. The last settings read-back reported them disabled.
- [ ] Confirm intended public repository settings, including branch protection, rulesets, Actions permissions, issues and wiki. Decide whether the verification branch should be visible at cutover.
- [ ] Approve the visibility change and confirm the private vulnerability reporting channel at cutover.
- [ ] Approve publishing the verified prerelease draft and its six assets.

**Recommendation:** **NO-GO for public publication now.** The release is ready for final operator review. Approve public disclosure, repository settings and publication separately. The repository and prerelease draft remain private.
