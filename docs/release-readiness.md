# Release readiness

The latest published Developer Preview is [v0.4.0](release-notes-v0.4.0.md). [Public checksums and verification](release-publication-v0.4.0.md) · [First public release](https://github.com/fdasabino/stresswire/releases/tag/v0.1.0) · [v0.1.0 publication record](checkpoint-g3-report.md)

| Gate | State |
| --- | --- |
| Candidate source | Record the exact reviewed commit and any intended version. Use a clean checkout. |
| Verification | Require the Linux verification and browser jobs for that commit, plus the hosted native platform workflow and its five archive smokes. |
| Candidate archives | The [distribution procedure](distribution.md) builds five CGO-free archives with checksums, SPDX and notices. Record the candidate run and artifact checksums alongside the decision. |
| Docker | Use the documented container smoke for any image included in a release. The v0.1.0 release record contains historical Docker verification. |
| Release approval | Approve the exact source, artifacts and support wording before creating a release tag or publishing. |
| Accessibility and browser support | See [accessibility review](accessibility-review.md) and [platform matrix](platform-compatibility.md) for verified scope and remaining manual checks. |
| Production endurance | **Open for production.** [B2 acceptance](checkpoint-b2-report.md#production-requirement) covers controlled beta only. Require a frozen build on dedicated native Linux amd64, uninterrupted 24-hour release and companion runs, independent reconciliation and resource review under the [original limits](../tests/qualification/README.md). |

## Distributed components and attribution

| Area | Inventory and evidence |
| --- | --- |
| Go runtime and standard library | Go 1.27.5, BSD-3-Clause and applicable Go notices and patent text. Copied from the selected toolchain. |
| Linked Go modules | `github.com/dustin/go-humanize` (MIT), `github.com/google/uuid` (BSD-3-Clause), `github.com/mattn/go-isatty` (MIT), `github.com/ncruces/go-strftime` (MIT), `github.com/remyoudompheng/bigfft` (BSD-3-Clause), `go.yaml.in/yaml/v3` (mixed MIT/Apache-2.0), `golang.org/x/sys` (BSD-3-Clause), and `modernc.org/libc`, `mathutil`, `memory` and `sqlite` (BSD-family module licences with additional notices where applicable). SQLite includes public-domain source and separately attributed components. The packaging script reads the compiled binary’s linked module versions and copies their licence and notice files. |
| Embedded console | React 19.3.1, React DOM 19.3.1 and Scheduler 0.28.0 (MIT). IBM Plex Mono and Sans 5.3.0 (OFL-1.1). Vite emits exact bundled versions and original licence text in the checked-in browser notices. |
| Build and verification dependencies | The Go module graph and sums are defined in `go.mod` and `go.sum`. Frontend build tooling and subdependencies are recorded in `web/package-lock.json`. Playwright and Playwright Core 1.66.0 (Apache-2.0) use a separate integrity-locked verification directory. Browser binaries, test tooling and source-only transitive Go dependencies are outside the executable SBOM. |
| Container runtime | The official distroless static Debian 13 base is supplied as a registry digest. Its package provenance and security update lifecycle are separate from the packaged executable. |

The source audit used the original licence files and generated bundled notices. The release builder uses `NOASSERTION` for Go-module licence declarations where it does not mechanically assert a single SPDX expression. Archive contents include those modules' original files. The reviewed linked and embedded licence terms can coexist with Apache 2.0 if their attribution and redistribution conditions are maintained. Final release approval covers the exact source, archives and container base digest. [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0), [OFL redistribution guidance](https://openfontlicense.org/how-to-use-ofl-fonts/)

## Before public distribution

Approve the final release revision and platform support wording. Build the public artifacts from that revision, regenerate checksums and SBOMs, and verify those exact artifacts. Public tagging and distribution require separate approval. [Distribution procedure](distribution.md), [remaining verification limits](checkpoint-g1-report.md#remaining-release-blockers-and-operator-actions)

## Publication sequence

1. **Freeze.** Record the clean reviewed main commit and tree, hosted checks, tag targets and existing release asset IDs and hashes. Confirm the new version is unused. Run two separate versioned platform dispatches at that commit. Reject a moved head. Archive the original workflow ZIP, payload, job URLs, toolchain and runner versions before the 30-day CI retention window expires.
2. **Compare.** Verify both [candidate payloads](distribution.md#candidate-verification). Compare the five archives and `SHA256SUMS` byte for byte. The outer workflow ZIP can have different transport metadata. Record both ZIP hashes separately. Stop on any payload discrepancy. Keep the first reviewed bytes for publication.
3. **Exercise.** Require five green native jobs, verified outage and inconclusive control, authenticated console exports, cleanup and the packaged Linux gate. Rehearse the [upgrade procedure](release-notes-v0.4.0.md#upgrading-from-an-earlier-preview) from v0.1.0, v0.1.1, v0.2.0 and v0.3.0 on private copies. Preserve suite and catalog revisions, original outcomes and redaction. Verify rollback using untouched backups.
4. **Stop for approval.** Present the exact SHA, digests, native and upgrade evidence, notes, limitations and recommendation. A candidate workflow grants no authority to create a tag or release.
5. **Only after explicit approval**, tag the reviewed SHA and verify its resolved commit. Stage a GitHub Developer Preview prerelease with the five original archives and checksum file. Check asset names, lengths and hashes against the first reviewed set. Never replace historical tags or assets.
6. **After publication**, download all six public files into an empty directory. Compare bytes and GitHub asset digests with the approved set. Repeat native installation and demo checks. Confirm the tag target, prerelease flag, prior release inventory and absence of unexpected assets. Halt promotion on any discrepancy.
7. **Align public references.** Update the installer manifest digest, version, revision, archive links, README, example instructions and CLI availability. Pin the packaged workflow to the reviewed fixture SHA, version and Linux amd64 archive digest together. Run it against the public download, including negative controls. Update the changelog and publication record. These references depend on hashes produced after the source freeze. Keep the original tag and packages unchanged.
