# Checkpoint G2 · v0.1.0 publication review

> Historical pre-publication review. Stresswire v0.1.0 was published on 11 December 2026. The [G3 publication report](checkpoint-g3-report.md) records the completed verification and public release.

**NO-GO for public publication today.** The proposed developer preview is built and locally verified. Publication needs exact-revision hosted checks, an operator decision on the private repository’s history and retained GitHub data, and an approved private vulnerability reporting channel at cutover. The intended project licence is Apache 2.0. The proposed release source is **`778e1a514324d960f6bb1edfd0047b31095d536c`**. This operator review is recorded separately from that revision.

## Verified repository and release baseline

| Item | Observed state |
| --- | --- |
| Checkpoint F | The annotated `checkpoint-f` tag peels to `df061e5f7e653ee1952466e022fd8327704b7f95`, also the current private `main`. |
| Completed G1 | The remote `feature/checkpoint-g` tip is `fc308c5e3cec679bcb9b8f9f8ee6977bca3d8c26`. Its documentation records hosted CI and native platform checks at `886fc7a9b928e991cc509a8829bb2089d2752f19`. [G1 evidence](checkpoint-g1-report.md) |
| Proposed G2 | `778e1a514324d960f6bb1edfd0047b31095d536c`, a local descendant of the G1 documentation tip. The checked-out branch and candidate clone were clean before packaging. The local branch now includes this review after the candidate commit. |
| GitHub | `origin` fetches and pushes to `https://github.com/fdasabino/stresswire.git`. Live read-back confirmed private visibility and default branch `main`. Existing checkpoint tags and the separate ImgBot branch were inventoried. |

The review of changes since F covered G1 workflow repair, the Windows SQLite fixture, packaging notices and the revised smoke checks. G2 changes the public documentation and release provenance only. The command passes one product version to the CLI and the management API. The versioned builder rejects an invalid version or a dirty tree before creating output. The console source and embedded assets match G1. The new local commits use the account’s GitHub noreply identity. [Go linker documentation](https://pkg.go.dev/cmd/link), [GitHub email reference](https://docs.github.com/en/account-and-profile/reference/email-addresses-reference)

## Independent onboarding

Used the [first-test tutorial](first-resilience-test.md) from a fresh clone of the proposed revision with empty Go module and build caches, no local Stresswire state, binaries or frontend dependencies, and a fresh Chrome session. The Apple M5 workstation ran macOS 27.2.1 and had Go 1.27.5 and Chrome installed. Times are elapsed from immediately after cloning. They include module download, compilation and the automated browser interactions. Tool installation and clone time are outside the measurement.

| Elapsed | Observed result |
| ---: | --- |
| 11.065 s | Source install completed. `version --json` reported the proposed full revision, `darwin/arm64` and `modified: false`. The untagged source build reported a Go pseudo-version. |
| 11.343 s | `init` wrote the three project files. Offline validation printed `Validation passed.` |
| 15.012 s | Generated suite exited `0`, JSON recorded `passed` and cleanup released, and JUnit contained zero failures or errors. |
| 15.191 s | Deliberate assertion failure exited `1`. JSON recorded `failed` and cleanup released, and JUnit contained one failure and zero errors. The standalone listener was released after each run. |
| 16.134 s | Managed mode started with a fresh SQLite catalog. Authenticated `status` worked. Chrome redeemed the code, showed the `bank` service, and logged out. |
| 16.175 s | Managed shutdown returned exit `0`, and all four tutorial ports were released. The expected SQLite file remained in the disposable project before cleanup. |

The earlier quickstart assumed `make` and left initialisation, the free loopback ports, fresh report filenames and browser authentication to separate pages. The revised tutorial documents them in sequence. The first verification attempt stalled in its own buffered readiness reader even though the listener was up. The unbuffered rerun completed the documented steps. There was no product or documentation failure in the corrected run.

## Release asset inventory

Built the following archives with `scripts/release.py --version v0.1.0` without a Git tag. Each archive contains one executable, `BUILDINFO.json`, an SPDX 2.3 inventory, `LICENSE`, `NOTICE`, embedded browser notices, the Go licence and patent notice, and notices for linked modules. Archive digests, executable digests, declared platform, CGO settings, module inventory and licence contents were verified after extraction. All five SPDX documents validated against the official schema. [Distribution instructions](distribution.md), [SPDX schema](https://github.com/spdx/spdx-spec/blob/v2.3.1/schemas/spdx-schema.json)

| Archive | Bytes | SHA-256 |
| --- | ---: | --- |
| `stresswire-v0.1.0-darwin-arm64.tar.gz` | 10,885,891 | `6bb4ffa8c7c05904f15ae896eaa091ea9dc6ffd83ac9ede68f30f5c33bffe165` |
| `stresswire-v0.1.0-darwin-amd64.tar.gz` | 11,496,621 | `57757c1f71e64f2d4eb5f0cd926c2eca85bb8d5caebdc48c854fc2e8045f9f75` |
| `stresswire-v0.1.0-linux-amd64.tar.gz` | 11,460,826 | `686c2489c5dd6035b34ed2dd8adfa090151d41dc88662b0d6cccc5268b587531` |
| `stresswire-v0.1.0-linux-arm64.tar.gz` | 10,620,952 | `a109d20e6435e8ef26b55c5e8c19798f04f06ee128203aa04d33a408dcdc4385` |
| `stresswire-v0.1.0-windows-amd64.zip` | 11,624,128 | `38404e458002bf9ef81207606223665e8f7041395bf94b09952b6d83e1b8e583` |

The sixth asset is `SHA256SUMS`, with SHA-256 `7f73ef5f369d4ce6da3930ad7b7172802aba24c1026be7e5efdb506139765fa8`. The six proposed uploads are in the ignored `dist/checkpoint-g2-v0.1.0/` directory alongside staging directories for local Docker builds. Release notes are in [docs/release-notes-v0.1.0.md](release-notes-v0.1.0.md).

- Native macOS arm64 ran the extracted executable and served `/app/`, hashed JavaScript and CSS, and `/app/licenses.md` byte for byte against the checked-in assets. The authenticated API reported product version `v0.1.0` and API version `v1`. The process exited cleanly and released both listeners.
- The extracted Intel Mac executable reported `v0.1.0` and the full revision and passed the banking suite with JSON and JUnit under Rosetta. The macOS arm64 binary and archive reproduced byte for byte in a second build.
- The extracted Linux archives built local images against the same immutable distroless base digest recorded in G1. The Docker host is an arm64 Linux VM. It ran the Linux arm64 executable on its native CPU architecture and the amd64 executable under CPU emulation. Both smokes checked UID/GID 65532, numeric loopback management, authenticated startup, standalone proxy and resilience execution, both report formats, SIGTERM exit status and cleanup. BuildKit warned about the lack of a default base argument and succeeded with the explicitly pinned base.
- The Windows amd64 archive was cross-built and extracted in G2. G1 supplies its native runtime and CLI evidence. The exact G2 packaged executable still needs a native Windows run.

## Verification checks

| Check | Result |
| --- | --- |
| `make lint test build`, `make verify` | Exit `0` on native macOS arm64. Formatting, vet, unit and integration suites, race detection, fuzz targets and build passed. |
| `make web-verify`, `go mod verify`, `go mod tidy -diff` | Exit `0`. The generated API types and console assets reproduced, and the module files matched. |
| `make vuln`, `npm --prefix web audit`, `npm --prefix tests/browser/compat audit` | Exit `0`. The available advisory sources reported zero findings. |
| `CGO_ENABLED=0 make smoke-managed smoke-resilience smoke-cli smoke-browser` | Exit `0`. Managed smoke distinguished an injected 503 from a genuine upstream 503 and recovered persisted revisions after graceful restart and forced termination. CLI reports, propagation recipes and the Chrome console smoke passed. |
| `make workload benchmark` | Exits `0`. Each of the two loopback workloads processed 10,000 asserted requests with 9,221 forwarded, 779 injected and 2,500 genuine upstream errors. Apple M5, macOS 27.2.1, Go 1.27.5, 16 workers, `GOMAXPROCS=10`. Benchmarks ran three one-second samples. These synthetic checks support no production throughput claim. |
| Hosted checks | G1 native platform, Linux CI, browser and passing/failing report gates passed on their recorded revisions. GitHub has not run the proposed G2 revision because it is local. |

## Publication security and repository hygiene

- Gitleaks 8.30.0 scanned an extracted tracked tree and all locally reachable Git history, including the remote ImgBot branch. Both scans flagged the same three fixed credentials in test and benchmark fixtures. Review found no production credential among those matches. Separate historical filename and path queries found no tracked databases, private keys, environment files, release binaries or development-machine home paths. The current module graph uses public module paths with no module replacements.
- Reviewed the 14 tracked design screenshots. They show synthetic console state. The nine PNG text metadata entries identify editing software. Replaced live design-review links in the proposed source with repository handoff links. Those links remain in existing history, as do personal email addresses in Git author/committer and tag metadata. A public visibility change exposes those historical records. The operator must explicitly accept that exposure or approve a separate remediation plan.
- GitHub currently has one closed ImgBot pull request, zero issues or releases, and four unexpired Actions artifacts named for the synthetic checkout or banking checks. Of 17 listed runs, 14 had downloadable log archives. The scan found zero matching GitHub tokens, AWS access keys, private key headers, personal email addresses or non-runner macOS home paths in those logs. Three run logs and the wiki Git endpoint were unavailable. Confirm those surfaces and the current artifact inventory at cutover. GitHub makes Actions history and logs visible after a private-to-public switch. [GitHub visibility consequences](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/setting-repository-visibility#changing-from-private-to-public)
- The private repository’s vulnerability-reporting status endpoint returned HTTP 404. GitHub documents private vulnerability reporting for public repositories. Enable and confirm it during the approved public cutover before publishing the release. The security policy uses that channel. [Private vulnerability reporting setup](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/configure-vulnerability-reporting/configure-for-a-repository)

## Public repository readiness checklist

- [x] Apache 2.0 `LICENSE`, `NOTICE`, third-party notices, contribution and security policies, changelog, issue and PR templates, and final release description reviewed.
- [x] Clean source onboarding, five archive and checksum checks, version and revision metadata, SPDX validation, macOS arm64 reproduction and embedded console delivery verified locally.
- [x] Scope the preview to the observed native Go and CLI platforms. G2 Docker evidence covers native-architecture Linux arm64 and emulated Linux amd64.
- [ ] Approve the existing history and all private repository surfaces for disclosure, including prior author addresses, design links, Action logs and artifacts. Review any rules affected by the visibility change.
- [ ] Authorise the private push and run CI and the native matrix at `778e1a514324d960f6bb1edfd0047b31095d536c`. Review any issue found before adopting the revision.
- [ ] Authorise the default-branch update, release tag, private release draft and asset upload. Enable and verify private vulnerability reporting at the separately approved visibility change before publishing.

**Remaining scope limits.** Use an operator-provisioned private NTFS directory on Windows. Windows ACL enforcement, console-control delivery and automatic browser launch remain unverified. Browser verification covers the tested Chrome and Playwright engines. Native Safari, assistive-technology coverage and browser-session expiry during an active run are deferred. Emulated Linux amd64 Docker evidence does not establish native amd64 Docker operation. A passing run establishes the behaviour covered by the configured assertions and available evidence.

## Proposed publication commands · approval required

Run the phases in order after the operator approves each external step. Use the exact source revision below, since the current branch also carries this operator review. Keep the existing private repository during hosted verification and draft review.

### 1. Verify and push the exact candidate privately

```sh
repo=fdasabino/stresswire
revision=778e1a514324d960f6bb1edfd0047b31095d536c
assets="$PWD/dist/checkpoint-g2-v0.1.0"

test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PRIVATE &&
  git merge-base --is-ancestor checkpoint-f "$revision" &&
  git push --atomic origin "$revision:refs/heads/feature/checkpoint-g"
```

Once the push runs are listed, watch both to completion and verify their head SHAs.

```sh
(
  for workflow in ci.yml platforms.yml; do
    run_id=$(gh run list --repo "$repo" --workflow "$workflow" --event push \
      --branch feature/checkpoint-g --commit "$revision" --limit 1 \
      --json databaseId --jq '.[0].databaseId') &&
      test -n "$run_id" && gh run watch "$run_id" --repo "$repo" --exit-status &&
      test "$(gh run view "$run_id" --repo "$repo" --json headSha --jq .headSha)" = "$revision" || exit 1
  done
)
```

### 2. Adopt the verified revision and stage the release privately

After the hosted review and approval, fast-forward `main` to the verified revision. Confirm the tag is absent locally and remotely, and verify all six proposed assets. This phase creates the candidate tag and uploads a private draft, so it requires explicit authorisation.

```sh
baseline=df061e5f7e653ee1952466e022fd8327704b7f95
main_ref=$(git ls-remote origin refs/heads/main) &&
  test "$(printf '%s\n' "$main_ref" | cut -f1)" = "$baseline" &&
  git merge-base --is-ancestor "$baseline" "$revision" &&
  test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PRIVATE &&
  git push origin "$revision:refs/heads/main"

main_ref=$(git ls-remote origin refs/heads/main) &&
  test "$(printf '%s\n' "$main_ref" | cut -f1)" = "$revision" &&
  test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PRIVATE &&
  existing_tag=$(git ls-remote --tags origin refs/tags/v0.1.0) &&
  test -z "$existing_tag" &&
  test -z "$(git tag --list v0.1.0)" &&
  (cd "$assets" &&
    printf '%s  %s\n' 7f73ef5f369d4ce6da3930ad7b7172802aba24c1026be7e5efdb506139765fa8 SHA256SUMS | shasum -a 256 -c - &&
    shasum -a 256 -c SHA256SUMS) &&
  git -c user.email=80074078+fdasabino@users.noreply.github.com tag -a v0.1.0 "$revision" \
    -m 'Stresswire v0.1.0 developer preview' &&
  git push origin refs/tags/v0.1.0:refs/tags/v0.1.0

tag_ref=$(git ls-remote origin 'refs/tags/v0.1.0^{}') &&
  tag_target=$(printf '%s\n' "$tag_ref" | cut -f1) &&
  test "$tag_target" = "$revision" &&
  test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PRIVATE &&
  notes=$(mktemp) &&
  git show "$revision:docs/release-notes-v0.1.0.md" > "$notes" &&
  gh release create v0.1.0 --repo "$repo" --verify-tag --draft --prerelease --latest=false \
    --title 'Stresswire v0.1.0 developer preview' --notes-file "$notes" \
    "$assets/SHA256SUMS" \
    "$assets/stresswire-v0.1.0-darwin-arm64.tar.gz" "$assets/stresswire-v0.1.0-darwin-amd64.tar.gz" \
    "$assets/stresswire-v0.1.0-linux-amd64.tar.gz" "$assets/stresswire-v0.1.0-linux-arm64.tar.gz" \
    "$assets/stresswire-v0.1.0-windows-amd64.zip"

roundtrip=$(mktemp -d) &&
  gh release download v0.1.0 --repo "$repo" --dir "$roundtrip" &&
  cmp "$assets/SHA256SUMS" "$roundtrip/SHA256SUMS" &&
  (cd "$roundtrip" && shasum -a 256 -c SHA256SUMS)
```

### 3. Approve public visibility and publish the reviewed draft

Confirm acceptance of history and repository disclosure before this phase. Visibility makes code and tags public before the release draft is published. Enable private reporting immediately and verify it before publishing the draft.

```sh
test "$(gh release view v0.1.0 --repo "$repo" --json isDraft --jq .isDraft)" = true &&
  test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PRIVATE &&
  gh repo edit "$repo" --visibility public --accept-visibility-change-consequences &&
  test "$(gh repo view "$repo" --json visibility --jq .visibility)" = PUBLIC &&
  gh api --method PUT "repos/$repo/private-vulnerability-reporting" &&
  test "$(gh api "repos/$repo/private-vulnerability-reporting" --jq .enabled)" = true &&
  gh release edit v0.1.0 --repo "$repo" --draft=false --prerelease --latest=false &&
  gh release view v0.1.0 --repo "$repo" --json url,tagName,isDraft,isPrerelease,assets
```
