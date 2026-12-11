# Checkpoint G3 · Final verification and private staging gate

**NO-GO for private staging pending the priority packaged Windows check.** The proposed Apache 2.0 developer preview is `v0.1.0` at **`778e1a514324d960f6bb1edfd0047b31095d536c`**. The authorised push fast-forwarded only the private `feature/checkpoint-g` branch to that SHA. The candidate descends from the approved G1 tip `fc308c5` and the annotated `checkpoint-f` tag at `df061e5`. The subsequent G2 operator-review commit `45121d7` is local. The release description and six candidate assets are ready for review.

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

## Existing packaged executables

The original archives were re-extracted. All five passed SHA-256, full revision, `v0.1.0`, clean `BUILDINFO.json`, executable architecture and binary digest, SPDX schema and notice checks. Four exact executables ran `version --json` and both banking cases, with exit `0` for success and `1` for the deliberate assertion failure. Their JSON and JUnit results and listener cleanup passed.

| Archive target | Execution evidence for the original packaged binary |
| --- | --- |
| macOS arm64 | **Verified locally, native.** Extracted executable reported the expected version, platform and clean revision. Both runs released the standalone listener. |
| macOS amd64 | **Verified locally, Rosetta.** Same checks on the extracted Intel executable. Hosted native evidence covers the source build. |
| Linux arm64 | **Verified locally, native CPU architecture in a Linux Docker VM.** The cached image executable matched the new extraction byte for byte. Private management, pass/fail reports, SIGTERM and resource cleanup passed. |
| Linux amd64 | **Verified locally, CPU emulation in the arm64 Linux Docker VM.** The cached image executable matched the archive. Private management, pass/fail reports, SIGTERM and resource cleanup passed. |
| Windows amd64 | **Runtime blocked.** Archive integrity, build metadata and the x86-64 PE executable were verified. Windows hosted tests used a source-installed executable. The existing workflow has no input or step for the original archive. No native Windows test host was available locally. |

The hosted Linux amd64 runner was allocated and passed its configured steps. The candidate workflow has no Docker step or delivery mechanism for these existing assets, so native hosted Docker execution was blocked. To close the packaged Windows gap, use an approved native Windows host with access to the unchanged archive, or explicitly approve a separate verification harness revision and private asset delivery to a hosted runner. Native amd64 Docker can use the same approval path. No candidate fix or new release revision was identified. [Platform workflow](../.github/workflows/platforms.yml), [candidate platform limits](platform-compatibility.md)

## Final release assets

Original assets under `dist/checkpoint-g2-v0.1.0/` were reused. The release description correctly treats hosted coverage as Go and CLI verification and limits Windows, browser and container claims to observed evidence. [Release description](release-notes-v0.1.0.md)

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
| Reviewed | Remote branches are `main`, `feature/checkpoint-g` and `imgbot`. The ImgBot branch and sole closed PR concern optimisation of 14 synthetic design screenshots. There are zero issues or releases. The product description is generic, with no external homepage or topics. GitHub detects Apache 2.0. Discussions and Pages are off. |
| Reviewed | The wiki setting is enabled. Its Git endpoint returned a not-found response. The signed-in web UI displayed **Create the first page**, confirming the current wiki is empty. |
| Reviewed | Six retained Actions artifacts were downloaded and inspected. Each contains only its documented synthetic JSON and JUnit reports. No credential-shaped or personal-path matches were found in those files. |
| Reviewed | Scanned 18 of 21 Actions run archives for credential patterns, personal email addresses and non-runner macOS home paths. No matches in the downloadable logs. The Git history scan again reported only the three known fixed synthetic credential fixtures. |
| Operator decision | Existing Git commits and two annotated checkpoint tags carry non-noreply email metadata. Older commits retain design-review URLs removed from the candidate. A visibility change exposes these historical records. Approve disclosure or choose a separate remediation plan. |
| Operator decision | The ruleset and effective-rule endpoints returned empty lists, and neither `main` nor `feature/checkpoint-g` has classic branch protection. Actions are enabled and repository-wide SHA pinning is optional, though candidate workflow actions are pinned. A public visibility flip disables push rulesets and exposes Actions history and logs. Review the intended public repository policy at cutover. [Visibility consequences](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/setting-repository-visibility#changing-from-private-to-public) |
| Unavailable | The same three historical workflow records returned HTTP 404 for logs. Their run metadata was available and each had zero allocated jobs. |
| Confirm at cutover | Dependency vulnerability alerts are disabled. The private vulnerability reporting and repository security advisories endpoints returned HTTP 404 on the private repository. These responses do not establish a working disclosure channel. Enable and confirm private vulnerability reporting during a separately approved public cutover. [GitHub configuration guidance](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/configure-vulnerability-reporting/configure-for-a-repository) |

Windows ACL enforcement, console-control shutdown and automatic browser launch remain outside the verified scope. Use a private local NTFS directory with operator-managed ACLs. Native Safari, assistive-technology coverage and mid-run browser-session expiry remain deferred. The reported tests establish only the configured assertions and available evidence.

## Private staging commands · separate approvals required

Use the following in a POSIX shell at the repository root. The steps are prepared for operator use after approval. Keep the repository private throughout staging. Run each step in order and verify its result before proceeding.

### Read-only preflight

```bash
repo=fdasabino/stresswire
revision=778e1a514324d960f6bb1edfd0047b31095d536c
baseline=df061e5f7e653ee1952466e022fd8327704b7f95
assets="$PWD/dist/checkpoint-g2-v0.1.0"
manifest=7f73ef5f369d4ce6da3930ad7b7172802aba24c1026be7e5efdb506139765fa8

(
  set -e
  test "$(git remote get-url --push origin)" = "https://github.com/$repo.git"
  test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PRIVATE
  ref=$(git ls-remote origin refs/heads/feature/checkpoint-g)
  test "$(printf '%s\n' "$ref" | cut -f1)" = "$revision"
  git merge-base --is-ancestor "$baseline" "$revision"
  cd "$assets"
  printf '%s  SHA256SUMS\n' "$manifest" | shasum -a 256 -c -
  shasum -a 256 -c SHA256SUMS
)
```

### 1. Approved fast-forward of remote `main`

```bash
(
  set -e
  test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PRIVATE
  ref=$(git ls-remote origin refs/heads/main)
  test "$(printf '%s\n' "$ref" | cut -f1)" = "$baseline"
  git merge-base --is-ancestor "$baseline" "$revision"
  git push --atomic origin "$revision:refs/heads/main"
  ref=$(git ls-remote origin refs/heads/main)
  test "$(printf '%s\n' "$ref" | cut -f1)" = "$revision"
)
```

### 2. Approved annotated tag on the exact candidate

```bash
(
  set -e
  test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PRIVATE
  ref=$(git ls-remote origin refs/heads/main)
  test "$(printf '%s\n' "$ref" | cut -f1)" = "$revision"
  ref=$(git ls-remote --tags origin refs/tags/v0.1.0)
  test -z "$ref"
  test -z "$(git tag --list v0.1.0)"
  git -c user.email=80074078+fdasabino@users.noreply.github.com tag -a v0.1.0 "$revision" \
    -m 'Stresswire v0.1.0 developer preview'
  git push --atomic origin refs/tags/v0.1.0:refs/tags/v0.1.0
  ref=$(git ls-remote origin 'refs/tags/v0.1.0^{}')
  test "$(printf '%s\n' "$ref" | cut -f1)" = "$revision"
)
```

### 3. Approved private prerelease draft

```bash
(
  set -e
  test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PRIVATE
  ref=$(git ls-remote origin 'refs/tags/v0.1.0^{}')
  test "$(printf '%s\n' "$ref" | cut -f1)" = "$revision"
  notes=$(mktemp)
  trap 'rm -f "$notes"' EXIT
  git show "$revision:docs/release-notes-v0.1.0.md" > "$notes"
  gh release create v0.1.0 --repo "$repo" --verify-tag --draft --prerelease --latest=false \
    --title 'Stresswire v0.1.0 developer preview' --notes-file "$notes"
)
```

### 4. Approved upload and private integrity round-trip

```bash
(
  set -e
  test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PRIVATE
  ref=$(git ls-remote origin 'refs/tags/v0.1.0^{}')
  test "$(printf '%s\n' "$ref" | cut -f1)" = "$revision"
  test "$(gh release view v0.1.0 --repo "$repo" --json isDraft,isPrerelease --jq '.isDraft and .isPrerelease')" = true
  (
    cd "$assets"
    printf '%s  SHA256SUMS\n' "$manifest" | shasum -a 256 -c -
    shasum -a 256 -c SHA256SUMS
  )
  gh release upload v0.1.0 --repo "$repo" \
    "$assets/SHA256SUMS" \
    "$assets/stresswire-v0.1.0-darwin-arm64.tar.gz" "$assets/stresswire-v0.1.0-darwin-amd64.tar.gz" \
    "$assets/stresswire-v0.1.0-linux-amd64.tar.gz" "$assets/stresswire-v0.1.0-linux-arm64.tar.gz" \
    "$assets/stresswire-v0.1.0-windows-amd64.zip"
  download=$(mktemp -d)
  gh release download v0.1.0 --repo "$repo" --dir "$download"
  cmp "$assets/SHA256SUMS" "$download/SHA256SUMS"
  test "$(find "$download" -type f | wc -l | tr -d ' ')" = 6
  (cd "$download" && shasum -a 256 -c SHA256SUMS)
  gh release view v0.1.0 --repo "$repo" --json tagName,isDraft,isPrerelease,assets
)
```

**Operator decisions:** Approve a native Windows verification path or explicitly accept that gap before staging. Decide separately on native hosted amd64 Docker scope. Authorise each private staging step only after reviewing the verified candidate and assets. Public visibility and publication require a separate disclosure and release decision.
